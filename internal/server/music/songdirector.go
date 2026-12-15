package music

// songdirector.go: the treatment and the prompts of every piece of a chopped song (see internal/music/director and specs/music-videoclip, "Every piece
// has its image and video prompts"). The treatment is written and approved first; the pieces are written from the approved one, in batches, and each
// can be edited or rewritten alone. What is written is kept in direction.json of the chop's folder and exported to pieces.json and prompts.md.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/assistant/llm"
	"veritmo/internal/music/chop"
	"veritmo/internal/music/director"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
)

// directTimeout bounds one call that writes with the model: a treatment, or the pieces of a whole song in batches (a model on the CPU is slow).
const directTimeout = 60 * time.Minute

// directingNow holds the folders whose prompts are being written with the model, each with its *directWork.
var directingNow sync.Map

// directWork is what a run of the director has done so far: what GET .../chop/direction answers while it goes (see directionWorking).
type directWork struct {
	mu      sync.Mutex
	task    string
	started time.Time
	// begun is when the first piece started: the speed of the pieces is measured from it, not from the treatment's or the model's load.
	begun    time.Time
	done, of int
	report   assist.Report
}

// note keeps where the model runs and how fast it writes, as the last call of the assistant found them.
func (w *directWork) note(a *assist.Assistant) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.report.Model, w.report.Device, w.report.Chosen, w.report.Placed, w.report.Why = a.Model, a.Device, a.Chosen, a.Placed, a.Why
	w.report.Notice, w.report.Reload = a.Notice, a.Notice != ""
	if a.TokensPerSecond > 0 {
		w.report.TokensPerSecond = a.TokensPerSecond
	}
}

// directionWorking is a run of the director that is going on.
type directionWorking struct {
	Task string `json:"task"`
	// Seconds is how long it has been going and Done and Of the pieces written of the ones to write (Of is zero for the treatment, which is one call).
	Seconds float64 `json:"seconds"`
	Done    int     `json:"done"`
	Of      int     `json:"of"`
	// SecondsLeft is estimated from the time the pieces done took (absent until the first batch is done).
	SecondsLeft float64 `json:"seconds_left,omitempty"`
	// Where, Notice and TokensPerSecond say where the model runs and how fast (the last call's).
	Where           string  `json:"where,omitempty"`
	Notice          string  `json:"notice,omitempty"`
	TokensPerSecond float64 `json:"tokens_per_second,omitempty"`
}

func (w *directWork) snapshot(now time.Time) directionWorking {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := directionWorking{Task: w.task, Seconds: now.Sub(w.started).Seconds(), Done: w.done, Of: w.of, Where: w.report.Placed, Notice: w.report.Notice, TokensPerSecond: w.report.TokensPerSecond}
	if w.done > 0 && w.of > w.done && !w.begun.IsZero() {
		out.SecondsLeft = now.Sub(w.begun).Seconds() / float64(w.done) * float64(w.of-w.done)
	}
	return out
}

// trackedChat is the model the director talks to, with the run listening: each answer says where the model runs and how fast, each batch how far it is.
type trackedChat struct {
	director.Chatter
	work *directWork
}

func (t trackedChat) Who() (string, string) {
	if n, ok := t.Chatter.(director.Named); ok {
		return n.Who()
	}
	return "", ""
}

func (t trackedChat) Chat(ctx context.Context, system, user string, maxTokens int) (string, error) {
	out, err := t.Chatter.Chat(ctx, system, user, maxTokens)
	if c, ok := t.Chatter.(askChatter); ok {
		t.work.note(c.a)
	}
	return out, err
}

func (t trackedChat) Progress(done, of int) {
	t.work.mu.Lock()
	defer t.work.mu.Unlock()
	t.work.done, t.work.of = done, of
	if done == 0 && t.work.begun.IsZero() {
		t.work.begun = time.Now()
	}
	if p, ok := t.Chatter.(director.Progresser); ok {
		p.Progress(done, of)
	}
}

// maxInstruction is the longest change a person may ask of a piece, in runes.
const maxInstruction = 600

type directedSong struct {
	id, folder, dir string
	song            director.Song
	manifest        chop.Manifest
}

type directorRequest struct {
	// Provider and Model say which model writes (empty: the one the assistant task is routed to).
	Provider string `json:"provider"`
	Model    string `json:"model"`
	// Idea is the person's own idea for the video (treatment).
	Idea string `json:"idea"`
	// Instruction is what to change in the piece (rewrite).
	Instruction string `json:"instruction"`
	// SingerShare is how many pieces of each chorus show the singer singing on camera (one when zero).
	SingerShare int `json:"singer_share"`
	// OnlyMissing writes the pieces that have no prompts and leaves the others as they are.
	OnlyMissing bool `json:"only_missing"`
	// OnlyReview writes again only the pieces that ended with faults the model did not put right or were written by the fallback (the `review_pieces` of the
	// answer); the others, and the ones the person wrote, are left as they are. With only_missing too, the pieces with no prompts are written as well.
	OnlyReview bool `json:"only_review"`
	// Pieces are the numbers of the pieces to write, chosen by the person: exactly those are written (again), even a piece with no faults or one they wrote
	// themselves, and only_missing and only_review are not looked at. A number that is not a piece of the chop is a 422.
	Pieces []int `json:"pieces"`
}

type directionResponse struct {
	Folder    string             `json:"folder"`
	Direction director.Direction `json:"direction"`
	Written   int                `json:"written"`
	Pieces    int                `json:"pieces"`
	// Review is how many pieces have faults the model did not put right, Fallback how many were written by the fallback; ReviewPieces are the numbers of
	// those pieces (the faults of each are in its `review`); Suggestion says what to try then.
	ReviewPieces []int  `json:"review_pieces,omitempty"`
	Review       int    `json:"review,omitempty"`
	Fallback     int    `json:"fallback,omitempty"`
	Suggestion   string `json:"suggestion,omitempty"`
	// Options are the models this server has that could write the pieces better (see directorOptions); present with Suggestion.
	Options []directorOption `json:"options,omitempty"`
	// Default is the model a request that names none writes with (the one the assistant task is routed to); present with Suggestion, whether or not it is
	// among the options (those are the larger ones).
	Default  *directorOption    `json:"default,omitempty"`
	Manifest *chop.Manifest     `json:"manifest,omitempty"`
	Prompts  []director.Prompts `json:"prompts,omitempty"`
	// Placement says where the model that wrote ran and how fast; Notice is in it when it ran where it was not meant to (see assist.Report). Working is
	// the run that is going on now, when one is (GET only).
	Placement *assist.Report    `json:"placement,omitempty"`
	Working   *directionWorking `json:"working,omitempty"`
}

// directed finds the song, its chop and what is needed to talk about it; it answers the error itself.
func (h *Handler) directed(w http.ResponseWriter, r *http.Request, idea string) (directedSong, bool) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return directedSong{}, false
	}
	variant, err := strconv.Atoi(r.PathValue("variant"))
	if err != nil || variant < 0 {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "variant must be a non-negative integer")
		return directedSong{}, false
	}
	track := r.PathValue("track")
	entry, cfg, err := h.ws.SongOf(id, track, variant)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return directedSong{}, false
	}
	folder := chopFolder(track, variant)
	dir, ok := h.ws.ConfinedArtifactPath(id, folder)
	if !ok {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "invalid folder")
		return directedSong{}, false
	}
	m, err := chop.ReadManifest(dir)
	if err != nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "this song has not been chopped: chop it first")
		return directedSong{}, false
	}
	lyrics := songLyrics(entry)
	title := entry.Title
	if title == "" {
		for _, t := range cfg.Tracks {
			if t.ID == entry.TrackID {
				title = t.DisplayTitle()
			}
		}
	}
	return directedSong{id: id, folder: folder, dir: dir, manifest: m,
		song: director.Song{Title: title, Style: entry.Caption, Lyrics: lyrics, Sections: sectionsOf(lyrics), Idea: strings.TrimSpace(idea)}}, true
}

// directorModel is the model that writes. A routing problem (consent, a provider that is gone) is an answer of its own, never a quiet fallback.
func (h *Handler) directorModel(w http.ResponseWriter, ctx context.Context, req directorRequest) (director.Chatter, bool) {
	if err := llm.Check(settings.TaskAssistant, req.Provider); err != nil && api.WriteRoutingError(w, err) {
		return nil, false
	}
	ctx = llm.WithProvider(ctx, req.Provider)
	// on the CPU the model needs the RAM the runs use, so it waits until none is in progress; on the GPUs it takes its turn in the lease (holdGPUs)
	if id, busy := h.ws.AnyBusy(); busy && assist.DeviceFromEnv() == assist.DeviceCPU && api.NeedsLocalMemory(ctx, settings.TaskAssistant) {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("run %s is queued or active and the model needs several GB of memory, so it waits until no run is in progress", id))
		return nil, false
	}
	var c director.Chatter
	var err error
	if h.directorSeam != nil {
		c, err = h.directorSeam(ctx, req.Model)
	} else {
		var a *assist.Assistant
		if a, err = assist.ForContext(ctx, req.Model); err == nil {
			name := "ollama"
			if res, rerr := llm.ForContext(ctx, settings.TaskAssistant); rerr == nil && res.Name != "" {
				name = res.Name
			}
			c = askChatter{a: a, provider: name}
		}
	}
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return nil, false
	}
	return c, true
}

// holdGPUs takes the GPUs for the whole run of the director when the model will use them: its batches are written one after another with the model
// loaded, a render that was queued before waits and one that comes after waits too, and the model is unloaded at the end. A render in progress is never
// interrupted: the director waits (up to ten minutes) and then answers who holds them.
func holdGPUs(w http.ResponseWriter, ctx context.Context, chat director.Chatter, label string) (context.Context, func(), bool) {
	c, ok := chat.(askChatter)
	if !ok {
		return ctx, func() {}, true
	}
	hctx, release, err := c.a.HoldGPUs(ctx, label, 0)
	if err != nil {
		if ctx.Err() == nil {
			api.WriteAssistError(w, err)
		}
		return ctx, func() {}, false
	}
	return hctx, release, true
}

// askChatter makes the assistant a director.Chatter.
type askChatter struct {
	a        *assist.Assistant
	provider string
}

// Who says which provider and model write: they are recorded on each piece.
func (c askChatter) Who() (string, string) { return c.provider, c.a.Model }

func (c askChatter) Chat(ctx context.Context, system, user string, maxTokens int) (string, error) {
	return c.a.Ask(ctx, system, user, maxTokens)
}

func (h *Handler) decodeDirector(w http.ResponseWriter, r *http.Request) (directorRequest, bool) {
	var req directorRequest
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
			return req, false
		}
	}
	return req, true
}

// lockDirecting takes the folder for the work that writes with the model; it answers when it is taken.
func lockDirecting(w http.ResponseWriter, dir, task string) (*directWork, bool) {
	work := &directWork{task: task, started: time.Now()}
	if _, busy := directingNow.LoadOrStore(dir, work); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "the prompts of this song are being written")
		return nil, false
	}
	return work, true
}

// exportDirection makes pieces.json and prompts.md carry what the director wrote, if it wrote anything. A chop or a change of the cuts calls it too:
// they write pieces.json again.
//
// old is the chop before this one (zero when there was none): a piece that kept its lines and moved its cuts a little keeps the prompts of the piece it was
// (see director.Direction.Inherit), the others have none until the director writes them.
func exportDirection(dir string, m, old chop.Manifest) error {
	d, err := director.Load(dir)
	if err != nil {
		return err
	}
	if d.Treatment == nil && len(d.Pieces) == 0 {
		return nil
	}
	if len(old.Pieces) > 0 {
		if inherited := d.Inherit(old, m); len(inherited) > 0 {
			if err := d.Save(dir); err != nil {
				return err
			}
		}
	}
	return director.Export(dir, m, d)
}

func (h *Handler) answerDirection(w http.ResponseWriter, s directedSong, d director.Direction, chat ...director.Chatter) {
	have, of := d.Complete(s.manifest)
	review, fallback := d.NeedReview(s.manifest)
	out := directionResponse{Folder: s.folder, Direction: d, Written: have, Pieces: of, Review: review, Fallback: fallback, ReviewPieces: d.ReviewPieces(s.manifest)}
	if len(chat) > 0 {
		if c, ok := chat[0].(askChatter); ok {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			rep := c.a.Report(ctx)
			cancel()
			out.Placement = &rep
		}
	} else if v, busy := directingNow.Load(s.dir); busy {
		now := v.(*directWork).snapshot(time.Now())
		out.Working = &now
	}
	if review+fallback > 2 {
		out.Default, out.Options = h.directorChoices(context.Background(), d)
		out.Suggestion = suggestionFor(review, fallback, out.Options)
	}
	api.WriteJSON(w, http.StatusOK, out)
}

// GET /api/projects/{id}/songs/{track}/{variant}/chop/direction
//
// The treatment and the prompts written for the pieces of the song's chop, and how many pieces have them.
func (h *Handler) handleSongDirection(w http.ResponseWriter, r *http.Request) {
	s, ok := h.directed(w, r, "")
	if !ok {
		return
	}
	d, err := director.Load(s.dir)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerDirection(w, s, d)
}

// POST /api/projects/{id}/songs/{track}/{variant}/chop/treatment   {idea?, provider?, model?}
//
// The director writes the treatment of the whole video (a fallback that says so when the model cannot). It is saved NOT approved: the person reads it,
// edits it with PUT and approves it before any piece is written. A new treatment replaces the one before.
func (h *Handler) handleSongTreatmentWrite(w http.ResponseWriter, r *http.Request) {
	req, ok := h.decodeDirector(w, r)
	if !ok {
		return
	}
	s, ok := h.directed(w, r, req.Idea)
	if !ok {
		return
	}
	chat, ok := h.directorModel(w, r.Context(), req)
	if !ok {
		return
	}
	work, locked := lockDirecting(w, s.dir, "treatment")
	if !locked {
		return
	}
	defer directingNow.Delete(s.dir)
	gctx, releaseGPUs, ok := holdGPUs(w, r.Context(), chat, "the director of "+s.song.Title)
	if !ok {
		return
	}
	defer releaseGPUs()
	ctx, cancel := context.WithTimeout(gctx, directTimeout)
	defer cancel()
	t := director.Treat(ctx, trackedChat{chat, work}, s.song)
	if r.Context().Err() != nil {
		return
	}
	d, err := director.Load(s.dir)
	if err == nil {
		d.Treatment = &t
		if err = d.Save(s.dir); err == nil {
			err = director.Export(s.dir, s.manifest, d)
		}
	}
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerDirection(w, s, d, chat)
}

// PUT /api/projects/{id}/songs/{track}/{variant}/chop/treatment   {logline, look, arc, cast, approved}
//
// The person's own treatment: it replaces the stored one, is marked as theirs when its text changed, and is approved when `approved` is true.
func (h *Handler) handleSongTreatmentSave(w http.ResponseWriter, r *http.Request) {
	s, ok := h.directed(w, r, "")
	if !ok {
		return
	}
	var in director.Treatment
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if err := in.Valid(); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	d, err := director.Load(s.dir)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	next := in
	next.By, next.Note, next.Idea = director.ByUser, "", ""
	next.CastApproved = false // only the approval of the cast (POST .../chop/cast/approve) approves it
	if old := d.Treatment; old != nil {
		next.Idea = old.Idea
		if sameTreatment(*old, in) {
			next.By, next.Note = old.By, old.Note
		}
		next.Cast = keepReferences(old.Cast, in.Cast)
		next.CastApproved = old.CastApproved && sameCast(old.Cast, next.Cast)
	}
	d.Treatment = &next
	if err := d.Save(s.dir); err == nil {
		err = director.Export(s.dir, s.manifest, d)
		if err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
	} else {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerDirection(w, s, d)
}

// keepReferences gives the members of the cast the person sends back the reference picture they had (by name), when the person's copy brings none: the
// pictures are made apart from the treatment's text and a client that edits the text must not lose them.
func keepReferences(old, now []director.CastMember) []director.CastMember {
	out := make([]director.CastMember, len(now))
	copy(out, now)
	for i, m := range out {
		if m.Reference != "" {
			continue
		}
		for _, o := range old {
			if strings.EqualFold(o.Name, m.Name) {
				out[i].Reference, out[i].ReferenceSource = o.Reference, o.ReferenceSource
			}
		}
	}
	return out
}

// sameCast says whether two casts are the same members with the same descriptions and pictures: the approval of the pictures holds only for them.
func sameCast(a, b []director.CastMember) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// withoutPictures is a treatment as the text it is made of: with no reference pictures and no approval of them.
func withoutPictures(t director.Treatment) director.Treatment {
	t.CastApproved = false
	cast := make([]director.CastMember, len(t.Cast))
	copy(cast, t.Cast)
	for i := range cast {
		cast[i].Reference, cast[i].ReferenceSource = "", ""
	}
	t.Cast = cast
	return t
}

func sameTreatment(a, b director.Treatment) bool {
	a, b = withoutPictures(a), withoutPictures(b)
	a.Approved, b.Approved, a.By, b.By, a.Note, b.Note, a.Idea, b.Idea = false, false, "", "", "", "", "", ""
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// POST /api/projects/{id}/songs/{track}/{variant}/chop/prompts   {provider?, model?, only_missing?}
//
// From the APPROVED treatment, the director writes the image prompt, the video prompt, the camera, the singer on camera and a note of continuity of
// every piece, in batches, each given the treatment and the last pieces written. A batch the model cannot write comes from the fallback, marked.
func (h *Handler) handleSongPromptsWrite(w http.ResponseWriter, r *http.Request) {
	req, ok := h.decodeDirector(w, r)
	if !ok {
		return
	}
	s, ok := h.directed(w, r, "")
	if !ok {
		return
	}
	d, err := director.Load(s.dir)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	d, chat, ok := h.writePrompts(w, r, s, req, d)
	if !ok {
		return
	}
	h.answerDirection(w, s, d, chat)
}

// writePrompts has the director write the prompts of the pieces of a song (only the ones that have none when req.OnlyMissing) from the approved treatment
// of d, saves them and exports them. It answers the error itself and says whether it did; the direction it returns is the one saved.
func (h *Handler) writePrompts(w http.ResponseWriter, r *http.Request, s directedSong, req directorRequest, d director.Direction) (director.Direction, director.Chatter, bool) {
	if d.Treatment == nil || !d.Treatment.Approved {
		api.Refuse(w, "approve the treatment of the video first: the prompts are written from it")
		return d, nil, false
	}
	chosen := map[int]bool{}
	for _, n := range req.Pieces {
		if n < 1 || n > len(s.manifest.Pieces) {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("pieces: %d is not a piece of this chop (it has %d)", n, len(s.manifest.Pieces)))
			return d, nil, false
		}
		chosen[n] = true
	}
	chat, ok := h.directorModel(w, r.Context(), req)
	if !ok {
		return d, nil, false
	}
	work, locked := lockDirecting(w, s.dir, "prompts")
	if !locked {
		return d, nil, false
	}
	defer directingNow.Delete(s.dir)
	gctx, releaseGPUs, ok := holdGPUs(w, r.Context(), chat, "the director of "+s.song.Title)
	if !ok {
		return d, nil, false
	}
	defer releaseGPUs()
	ctx, cancel := context.WithTimeout(gctx, directTimeout)
	defer cancel()
	treatment := *d.Treatment
	briefs := director.Briefs(s.manifest)
	if len(chosen) > 0 {
		var todo []director.Brief
		for i, p := range s.manifest.Pieces {
			if chosen[p.N] {
				todo = append(todo, briefs[i])
			}
		}
		briefs = todo
	} else if req.OnlyMissing || req.OnlyReview {
		again := map[int]bool{}
		if req.OnlyReview {
			for _, n := range d.ReviewPieces(s.manifest) {
				again[n] = true
			}
		}
		var todo []director.Brief
		for i, p := range s.manifest.Pieces {
			if _, has := d.For(p.FromSample, p.ToSample); (!has && req.OnlyMissing) || again[p.N] {
				todo = append(todo, briefs[i])
			}
		}
		briefs = todo
		if len(briefs) == 0 { // nothing to write: the model is not asked and nothing changes
			return d, chat, true
		}
	}
	// a batch is written from the pieces before it, so the character stays: the ones already written before the first piece of the work
	var before []director.Prompts
	if len(briefs) > 0 && briefs[0].N > 1 {
		if b, _ := d.Around(s.manifest, briefs[0].N); b != nil {
			before = []director.Prompts{*b}
		}
	}
	s.song.SingerShare = req.SingerShare
	written := director.Pieces(ctx, trackedChat{chat, work}, treatment, s.song, briefs, before)
	if r.Context().Err() != nil {
		return d, nil, false
	}
	// what was written while the model worked (the person's edits) is not lost: the direction is read again before the pieces are put in it
	d, err := director.Load(s.dir)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return d, nil, false
	}
	byN := map[int]chop.Piece{}
	for _, p := range s.manifest.Pieces {
		byN[p.N] = p
	}
	for i, b := range briefs {
		p := byN[b.N]
		d.Set(p.FromSample, p.ToSample, written[i])
	}
	if err := d.Save(s.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return d, nil, false
	}
	if err := director.Export(s.dir, s.manifest, d); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return d, nil, false
	}
	return d, chat, true
}

// chopPieceOf is piece n of the chop, answering when it does not exist.
func chopPieceOf(w http.ResponseWriter, r *http.Request, m chop.Manifest) (chop.Piece, bool) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err == nil {
		for _, p := range m.Pieces {
			if p.N == n {
				return p, true
			}
		}
	}
	api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "this chop has no piece "+r.PathValue("n"))
	return chop.Piece{}, false
}

type promptsEdit struct {
	ImagePrompt    *string `json:"image_prompt"`
	VideoPrompt    *string `json:"video_prompt"`
	Camera         *string `json:"camera"`
	SingerOnCamera *bool   `json:"singer_on_camera"`
	ContinuityNote *string `json:"continuity_note"`
}

// PUT /api/projects/{id}/songs/{track}/{variant}/chop/prompts/{n}   {image_prompt?, video_prompt?, camera?, singer_on_camera?, continuity_note?}
//
// The person changes the prompts of piece n: only the fields they send change, and the piece is marked as theirs. The other pieces are not touched.
func (h *Handler) handleSongPromptsEdit(w http.ResponseWriter, r *http.Request) {
	s, ok := h.directed(w, r, "")
	if !ok {
		return
	}
	p, ok := chopPieceOf(w, r, s.manifest)
	if !ok {
		return
	}
	var in promptsEdit
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	d, err := director.Load(s.dir)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	cur, _ := d.For(p.FromSample, p.ToSample)
	if in.ImagePrompt != nil {
		cur.ImagePrompt = strings.TrimSpace(*in.ImagePrompt)
	}
	if in.VideoPrompt != nil {
		cur.VideoPrompt = strings.TrimSpace(*in.VideoPrompt)
	}
	if in.Camera != nil {
		cur.Camera = strings.TrimSpace(*in.Camera)
	}
	if in.SingerOnCamera != nil {
		cur.SingerOnCamera = *in.SingerOnCamera
	}
	if in.ContinuityNote != nil {
		cur.ContinuityNote = strings.TrimSpace(*in.ContinuityNote)
	}
	if cur.ImagePrompt == "" || cur.VideoPrompt == "" {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "a piece needs an image prompt and a video prompt")
		return
	}
	cur.By, cur.Note, cur.Review, cur.Provider, cur.Model = director.ByUser, "", nil, "", ""
	d.Set(p.FromSample, p.ToSample, cur)
	if err := d.Save(s.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	if err := director.Export(s.dir, s.manifest, d); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerDirection(w, s, d)
}

// POST /api/projects/{id}/songs/{track}/{variant}/chop/prompts/{n}/rewrite   {instruction?, provider?, model?}
//
// The director writes piece n again with the treatment and the prompts of the pieces before and after it in view. Only piece n changes; if the model
// cannot write it, it is an error and the piece keeps what it had.
func (h *Handler) handleSongPromptsRewrite(w http.ResponseWriter, r *http.Request) {
	req, ok := h.decodeDirector(w, r)
	if !ok {
		return
	}
	if len([]rune(req.Instruction)) > maxInstruction {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("the instruction is longer than %d characters", maxInstruction))
		return
	}
	s, ok := h.directed(w, r, "")
	if !ok {
		return
	}
	p, ok := chopPieceOf(w, r, s.manifest)
	if !ok {
		return
	}
	d, err := director.Load(s.dir)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	if d.Treatment == nil || !d.Treatment.Approved {
		api.Refuse(w, "approve the treatment of the video first: the prompts are written from it")
		return
	}
	chat, ok := h.directorModel(w, r.Context(), req)
	if !ok {
		return
	}
	work, locked := lockDirecting(w, s.dir, "a piece")
	if !locked {
		return
	}
	defer directingNow.Delete(s.dir)
	gctx, releaseGPUs, ok := holdGPUs(w, r.Context(), chat, "the director of "+s.song.Title)
	if !ok {
		return
	}
	defer releaseGPUs()
	ctx, cancel := context.WithTimeout(gctx, directTimeout)
	defer cancel()
	before, after := d.Around(s.manifest, p.N)
	var brief director.Brief
	for _, b := range director.Briefs(s.manifest) {
		if b.N == p.N {
			brief = b
		}
	}
	s.song.SingerShare = req.SingerShare
	got, err := director.Rewrite(ctx, trackedChat{chat, work}, *d.Treatment, s.song, brief, before, after, strings.TrimSpace(req.Instruction))
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		api.WriteError(w, http.StatusBadGateway, api.CodeUnavailable, err.Error())
		return
	}
	d, err = director.Load(s.dir)
	if err == nil {
		d.Set(p.FromSample, p.ToSample, got)
		if err = d.Save(s.dir); err == nil {
			err = director.Export(s.dir, s.manifest, d)
		}
	}
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerDirection(w, s, d, chat)
}

// sectionsOf are the sections the written lyrics have, by their tags, in order and without repeats.
func sectionsOf(lyrics string) []string {
	var out []string
	seen := map[string]bool{}
	for _, tag := range videoclip.LineTags(lyrics) {
		if !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	return out
}
