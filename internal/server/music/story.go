package music

// story.go: from a story to a film (change add-story-to-film). The steps follow the videoclip's, each with its approval: the story and its length, the treatment,
// the beats with their dialogue, the cast and its costumes, the voices, the prompts and the film. The story lives in the `story/` folder of a video project, as
// the chop of a song lives in the folder of its song; the project is made in place by POST /api/projects/{id}/story/project. The writing is internal/story; this
// file is the routes: the state, its view and the steps that write with the model (the treatment, the beats).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"veritmo/internal/music/director"
	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
	"veritmo/internal/story"
)

// storyCtx is the story of a project: where it is kept.
type storyCtx struct {
	id, dir string
}

// storyLocks make the changes of one story one at a time (a model writing takes minutes: that is directingNow; these are the quick read-and-write ones).
var storyLocks sync.Map

func (c storyCtx) lock() func() {
	m, _ := storyLocks.LoadOrStore(c.dir, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// storyOf finds the project of the path and its story; it answers the error itself. A story is made in a video project.
func (h *Handler) storyOf(w http.ResponseWriter, r *http.Request) (storyCtx, bool) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return storyCtx{}, false
	}
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil || cfg.Output.Mode != config.ModeVideo {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("project %q is not a video project: a story is made into one", id))
		return storyCtx{}, false
	}
	return storyCtx{id: id, dir: filepath.Join(h.ws.ProjectDir(id), story.Dir)}, true
}

// storyView is what every route of the story answers: the state, the shots the beats make, what is wrong and the next step.
type storyView struct {
	Input     *story.Input                `json:"input,omitempty"`
	Treatment *story.Treatment            `json:"treatment,omitempty"`
	Plan      *story.Plan                 `json:"plan,omitempty"`
	Voices    map[string]story.Voice      `json:"voices,omitempty"`
	Prompts   map[string]director.Prompts `json:"prompts,omitempty"`
	Score     *story.Score                `json:"score,omitempty"`
	// Shots are the beats cut into the scenes of the film (see story.Shots) and Seconds how long the film lasts as planned.
	Shots   []storyShot `json:"shots,omitempty"`
	Seconds float64     `json:"seconds,omitempty"`
	// Faults are what the checks find in the beats (the same text is in the review of each beat) and Warnings what the person should know.
	Faults   []string `json:"faults,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	// Next is the step to take: story, treatment, approve-treatment, beats, approve-beats, cast, costumes, voices, prompts or project.
	Next    string            `json:"next"`
	Working *directionWorking `json:"working,omitempty"`
}

// storyShot is a shot with its scene id and its place by name.
type storyShot struct {
	story.Shot
	Scene string `json:"scene"`
	Name  string `json:"place_name,omitempty"`
}

func (h *Handler) storyViewOf(c storyCtx, st story.State) storyView {
	v := storyView{Treatment: st.Treatment, Plan: st.Plan, Voices: st.Voices, Prompts: st.Prompts, Score: st.Score}
	if st.Input.Text != "" {
		in := st.Input
		v.Input = &in
	}
	if st.Treatment != nil && st.Plan != nil && len(st.Plan.Beats) > 0 {
		shots := story.Shots(st.Plan.Beats, st.Voices, st.Measured)
		parts := story.PartsOf(shots)
		for _, s := range shots {
			name := ""
			if s.Place >= 0 && s.Place < len(st.Treatment.Sets) {
				name = st.Treatment.Sets[s.Place]
			}
			v.Shots = append(v.Shots, storyShot{Shot: s, Scene: s.ID(parts[s.Beat]), Name: name})
			v.Seconds += s.Seconds
		}
		v.Faults = story.FaultsOf(*st.Treatment, st.Input, st.Plan.Beats)
	}
	v.Next = storyNext(st, v, h.storyVoicesChecked())
	if w, busy := directingNow.Load(c.dir); busy {
		now := w.(*directWork).snapshot(time.Now())
		v.Working = &now
	}
	return v
}

// storyNext is the step the person is at.
func storyNext(st story.State, v storyView, voices []story.VoiceInfo) string {
	t := st.Treatment
	switch {
	case st.Input.Text == "":
		return "story"
	case t == nil:
		return "treatment"
	case !t.Approved:
		return "approve-treatment"
	case st.Plan == nil || len(st.Plan.Beats) == 0:
		return "beats"
	case !st.Plan.Approved:
		return "approve-beats"
	}
	for _, m := range t.Cast {
		if m.Reference == "" || !t.CastApproved {
			return "cast"
		}
	}
	for _, c := range t.Costumes {
		if c.Reference == "" {
			return "costumes"
		}
	}
	if !t.CastApproved {
		return "cast"
	}
	if len(story.CheckVoices(*t, *st.Plan, st.Voices, voices)) > 0 {
		return "voices"
	}
	for _, s := range v.Shots {
		if _, ok := st.Prompts[s.Scene]; !ok {
			return "prompts"
		}
	}
	return "project"
}

// answerStory writes the view of the story as it is on disk.
func (h *Handler) answerStory(w http.ResponseWriter, c storyCtx, st story.State) {
	api.WriteJSON(w, http.StatusOK, h.storyViewOf(c, st))
}

// loadStory reads the state of the story; it answers the error itself.
func (h *Handler) loadStory(w http.ResponseWriter, c storyCtx) (story.State, bool) {
	st, err := story.Load(c.dir)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return st, false
	}
	return st, true
}

// lockStoryWork takes the story for work that writes with the model; it answers when it is taken.
func lockStoryWork(w http.ResponseWriter, dir, task string) (*directWork, bool) {
	work := &directWork{task: task, started: time.Now()}
	if _, busy := directingNow.LoadOrStore(dir, work); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this story is being written")
		return nil, false
	}
	return work, true
}

// storyWriter is the model that writes, held (the GPUs and the work lock) until done is called; it answers when it cannot be had.
func (h *Handler) storyWriter(w http.ResponseWriter, r *http.Request, c storyCtx, req directorRequest, task string) (chat director.Chatter, ctx context.Context, done func(), ok bool) {
	chat, ok = h.directorModel(w, r.Context(), req)
	if !ok {
		return nil, nil, nil, false
	}
	work, locked := lockStoryWork(w, c.dir, task)
	if !locked {
		return nil, nil, nil, false
	}
	gctx, release, ok := holdGPUs(w, r.Context(), chat, "the director of the story "+c.id)
	if !ok {
		directingNow.Delete(c.dir)
		return nil, nil, nil, false
	}
	tctx, cancel := context.WithTimeout(gctx, directTimeout)
	return trackedChat{chat, work}, tctx, func() { cancel(); release(); directingNow.Delete(c.dir) }, true
}

// POST /api/projects/{id}/story   {text, mode, seconds?, language, idea?, provider?, model?}
//
// The story and how long the film is (mode narrative: what the story needs; timed: seconds, within 15 %). The director writes the treatment from it:
// the logline, the look, the arc, the cast, the places and the costumes. It is saved NOT approved. A new story replaces the one before, with everything made
// from it.
func (h *Handler) handleStoryWrite(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	var req struct {
		story.Input
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	in := req.Input
	in.Text, in.Language, in.Idea = strings.TrimSpace(in.Text), strings.TrimSpace(in.Language), strings.TrimSpace(in.Idea)
	if err := in.Valid(); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	chat, ctx, done, ok := h.storyWriter(w, r, c, directorRequest{Provider: req.Provider, Model: req.Model}, "treatment")
	if !ok {
		return
	}
	defer done()
	t := story.Treat(ctx, chat, in)
	if r.Context().Err() != nil {
		return
	}
	unlock := c.lock()
	defer unlock()
	st := story.State{Input: in, Treatment: &t}
	if err := st.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, st)
}

// DELETE /api/projects/{id}/story
//
// Throws the story away so that the project can start from a blank one: the text, the treatment, the beats, the voices, the prompts and the score, with the pictures
// of the cast and of the costumes and the lines spoken (all of the project's story folder). What the story already made stays: the scenes of the project (the film
// as it was made, if it was), their sources (the cast pictures the film redraws from are copies in sources/) and the song of the score, which is a project of its own.
// It answers 204 whether there was a story or not, 409 while a model is writing it, 404 for an unknown project and 422 for one that is not a video project.
func (h *Handler) handleStoryDelete(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	if _, locked := lockStoryWork(w, c.dir, "delete"); !locked { // the same exclusion as writing, so no model writes into a folder that goes away
		return
	}
	defer directingNow.Delete(c.dir)
	unlock := c.lock()
	defer unlock()
	if err := os.RemoveAll(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/projects/{id}/story
//
// The story as it is: what each step wrote, the shots the beats make, what the checks find and the step to take next.
func (h *Handler) handleStoryGet(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	h.answerStory(w, c, st)
}

// PUT /api/projects/{id}/story/treatment   {logline, look, arc, cast, places (sets), costumes, genders, approved}
//
// The person's own treatment: it replaces the stored one and is approved when `approved` is true. The pictures of the cast and of the costumes made before are
// kept for the members and costumes that are still there; any change of the cast or of the costumes takes the approval of the cast back, and a change of the
// places or the names of the cast takes the approval of the beats back.
func (h *Handler) handleStoryTreatmentSave(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	var in story.Treatment
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if err := in.Valid(); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	in.FoldGenders()
	unlock := c.lock()
	defer unlock()
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if st.Input.Text == "" {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this project has no story yet: send it first")
		return
	}
	next := in
	next.By, next.Note, next.Idea = director.ByUser, "", ""
	next.CastApproved = false // only POST .../story/cast/approve approves the cast
	if old := st.Treatment; old != nil {
		next.Idea = old.Idea
		if sameStoryTreatment(*old, in) {
			next.By, next.Note = old.By, old.Note
		}
		next.Cast = keepReferences(old.Cast, in.Cast)
		next.Costumes = keepCostumePictures(old.Costumes, in.Costumes)
		next.CastApproved = old.CastApproved && sameCast(old.Cast, next.Cast) && sameCostumes(old.Costumes, next.Costumes)
		if st.Plan != nil && !(samePlaces(old.Sets, next.Sets) && sameNames(old.Cast, next.Cast)) {
			st.Plan.Approved = false
		}
	}
	st.Treatment = &next
	if err := st.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, st)
}

// keepCostumePictures gives the costumes the person sends back the picture they had (same member, place or beats, and clothes), when the copy brings none.
func keepCostumePictures(old, now []story.Costume) []story.Costume {
	out := make([]story.Costume, len(now))
	copy(out, now)
	for i, c := range out {
		if c.Reference != "" {
			continue
		}
		for _, o := range old {
			if strings.EqualFold(o.Member, c.Member) && strings.EqualFold(o.Place, c.Place) && o.FromBeat == c.FromBeat && o.ToBeat == c.ToBeat && strings.TrimSpace(o.Look) == strings.TrimSpace(c.Look) {
				out[i].Reference, out[i].ReferenceSource = o.Reference, o.ReferenceSource
			}
		}
	}
	return out
}

func sameCostumes(a, b []story.Costume) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func samePlaces(a, b []string) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func sameNames(a, b []director.CastMember) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i].Name, b[i].Name) {
			return false
		}
	}
	return true
}

// sameStoryTreatment says whether two treatments are the same text: the pictures, the approvals and who wrote it do not count.
func sameStoryTreatment(a, b story.Treatment) bool {
	strip := func(t story.Treatment) story.Treatment {
		t.Treatment = withoutPictures(t.Treatment)
		t.Treatment.Approved, t.Treatment.By, t.Treatment.Note, t.Treatment.Idea = false, "", "", ""
		cs := make([]story.Costume, len(t.Costumes))
		copy(cs, t.Costumes)
		for i := range cs {
			cs[i].Reference, cs[i].ReferenceSource = "", ""
		}
		t.Costumes = cs
		return t
	}
	x, _ := json.Marshal(strip(a))
	y, _ := json.Marshal(strip(b))
	return string(x) == string(y)
}

// POST /api/projects/{id}/story/beats   {provider?, model?}
//
// From the APPROVED treatment, the director writes the beats: where each happens, who is in it, what happens and what they say. It is checked (a line with no
// speaker or by someone who is not in the beat, a line over 220 characters, too many people, and for a timed story the length within 15 % of the target,
// rewritten once); what stays wrong is in the review of its beat. The beats are saved NOT approved and the prompts and the voices' timings made for the beats
// before are dropped.
func (h *Handler) handleStoryBeatsWrite(w http.ResponseWriter, r *http.Request) {
	req, ok := h.decodeDirector(w, r)
	if !ok {
		return
	}
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if st.Treatment == nil || !st.Treatment.Approved {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "the treatment is not approved yet: read it, edit it and approve it first")
		return
	}
	chat, ctx, done, ok := h.storyWriter(w, r, c, req, "beats")
	if !ok {
		return
	}
	defer done()
	p := story.WriteBeats(ctx, chat, *st.Treatment, st.Input)
	if r.Context().Err() != nil {
		return
	}
	unlock := c.lock()
	defer unlock()
	if st, ok = h.loadStory(w, c); !ok {
		return
	}
	st.Plan, st.Prompts, st.Measured = &p, nil, nil
	if err := st.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, st)
}

// PUT /api/projects/{id}/story/beats   {beats, approved}
//
// The person's own beats: they replace the stored ones, are checked the same way (the faults are put in the review of each beat), and are approved when
// `approved` is true and nothing is wrong with them (otherwise 422 says what). A change of the beats drops the prompts written for the shots before.
func (h *Handler) handleStoryBeatsSave(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	var in struct {
		Beats    []story.Beat `json:"beats"`
		Approved bool         `json:"approved"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if len(in.Beats) == 0 {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "a film needs at least one beat")
		return
	}
	unlock := c.lock()
	defer unlock()
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if st.Treatment == nil || !st.Treatment.Approved {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "the treatment is not approved yet: the beats are written from it")
		return
	}
	faults := story.FaultsOf(*st.Treatment, st.Input, in.Beats)
	if in.Approved && len(faults) > 0 {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the beats cannot be approved with these faults: "+strings.Join(faults, "; "))
		return
	}
	by := director.ByUser
	next := story.Plan{Beats: in.Beats, By: by, Approved: in.Approved}
	if old := st.Plan; old != nil {
		if sameBeats(old.Beats, in.Beats) {
			next.By, next.Provider, next.Model, next.Note = old.By, old.Provider, old.Model, old.Note
		} else {
			st.Prompts, st.Measured = nil, nil
		}
	}
	for i := range next.Beats {
		next.Beats[i].Review = nil
	}
	for _, f := range story.CheckBeatsFor(*st.Treatment, st.Input, next.Beats) {
		if f.Beat >= 0 && f.Beat < len(next.Beats) {
			next.Beats[f.Beat].Review = append(next.Beats[f.Beat].Review, f.What)
		}
	}
	st.Plan = &next
	if err := st.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, st)
}

func sameBeats(a, b []story.Beat) bool {
	strip := func(bs []story.Beat) []story.Beat {
		out := make([]story.Beat, len(bs))
		copy(out, bs)
		for i := range out {
			out[i].Review = nil
		}
		return out
	}
	x, _ := json.Marshal(strip(a))
	y, _ := json.Marshal(strip(b))
	return string(x) == string(y)
}
