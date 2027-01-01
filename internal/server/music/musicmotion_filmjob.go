package music

// musicmotion_filmjob.go: the whole film of a piece in a look as one job (add-film-looks 5.4): it hears the words, plans and draws, one after
// another in the background. `film` in the piece says where it is and how long is left.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/music/songmap"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
	"veritmo/internal/server/generation"
	"veritmo/internal/video/motion"
)

// The steps a film ends in; the others are the steps of musicmotion that are measured.
const (
	filmDone      = "done"
	filmFailed    = "failed"
	filmCancelled = "cancelled"
)

// filmSteps are the steps that work, in order.
var filmSteps = []string{musicmotion.FilmHear, musicmotion.FilmThink, musicmotion.FilmDraw}

const filmInterrupted = "interrupted: the server stopped before it ended; ask for the film again and it goes on from what is done"

// How long stopping waits for the job to let the piece go, and how often the drawing is looked at.
const (
	filmStopWait  = 20 * time.Second
	filmDrawEvery = 500 * time.Millisecond
)

// FilmStatus is `film` in a piece: where its whole film is.
type FilmStatus struct {
	// Step is listening, planning, drawing, done, failed or cancelled.
	Step string `json:"step"`
	// Done and Total count the step that can be counted, the drawing, out of 100; 0 and 0 otherwise.
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Error string `json:"error,omitempty"`
	// Notes are what the person should know of how it went (words not heard, a film the model did not plan).
	Notes []string `json:"notes"`
	// CodedNotes are the same things, one by one, with a code and its data (see musicmotion_notes.go); absent when there is none, and in a
	// film made before they were kept, whose Notes are then all there is.
	CodedNotes []FilmNote `json:"coded_notes,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	// StepStartedAt is when the step began; SecondsLeft what is left of the whole film, absent when it is not known.
	StepStartedAt *time.Time `json:"step_started_at,omitempty"`
	SecondsLeft   *int       `json:"seconds_left,omitempty"`
}

// filmState is the film as it is kept with the piece.
type filmState struct {
	FilmStatus
	// Ahead is the forecast of each step still to do, in seconds on this machine.
	Ahead map[string]float64 `json:"ahead,omitempty"`
	// RunBefore is the render the piece had when the film started and RunID the one the film launched: a later render makes its failure old.
	RunBefore string `json:"run_before,omitempty"`
	RunID     string `json:"run_id,omitempty"`
	// Drawn says what the video there is was drawn from, scene by scene: what did not change since is not drawn again.
	Drawn []string `json:"drawn,omitempty"`
}

// working says the job has not ended: a step kept by an earlier version counts as under way too, so that it reads as interrupted.
func (s filmState) working() bool {
	return s.Step != filmDone && s.Step != filmFailed && s.Step != filmCancelled
}

// filmJob is a film being made.
type filmJob struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// filmJobs are the films being made, by piece.
type filmJobs struct {
	mu   sync.Mutex
	jobs map[string]*filmJob
}

func (f *filmJobs) add(id string, j *filmJob) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.jobs == nil {
		f.jobs = map[string]*filmJob{}
	}
	f.jobs[id] = j
}

func (f *filmJobs) get(id string) (*filmJob, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	return j, ok
}

// remove forgets a job, unless the piece has another one by now.
func (f *filmJobs) remove(id string, j *filmJob) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.jobs[id] == j {
		delete(f.jobs, id)
	}
}

func (h *Handler) saveFilmState(id string, s filmState) {
	raw, _ := json.MarshalIndent(s, "", "  ")
	_ = h.place(id).WriteDoc(musicmotion.DocFilmRun, raw)
	h.syncPieceState(id) // the lists filter and count a film being made as running
}

// filmStateOf reads the film of a piece. One that was working when the server stopped reads as failed.
func (h *Handler) filmStateOf(id string) (filmState, bool) {
	var s filmState
	raw, ok := h.place(id).ReadDoc(musicmotion.DocFilmRun)
	if !ok || json.Unmarshal(raw, &s) != nil {
		return filmState{}, false
	}
	if _, running := h.films.get(id); s.working() && !running {
		s.Step, s.Error, s.StepStartedAt, s.Ahead = filmFailed, filmInterrupted, nil, nil
	}
	return s, true
}

// filmStatusOf is `film` of a piece, with what is counted and what is left as they are now.
func (h *Handler) filmStatusOf(info *pieceInfo) *FilmStatus {
	s, ok := h.filmStateOf(info.ID)
	if !ok {
		return nil
	}
	out := s.FilmStatus
	if info.FromFilm != "" && out.Error == filmInterrupted {
		out.Error = "interrupted: the server stopped before the video of the copy was drawn; delete the copy and make it again"
	}
	if out.Notes == nil {
		out.Notes = []string{}
	}
	if out.Step == musicmotion.FilmDraw {
		out.Total = 100
		if run, err := h.ws.RunRecord(s.RunID); s.RunID != "" && err == nil {
			script, _ := musicmotion.LoadScriptAt(h.place(info.ID))
			out.Done = h.gen.ProgressOf(run, 3*len(script.Pieces)+1)
		}
	}
	if s.working() && out.StepStartedAt != nil {
		out.SecondsLeft = secondsLeft(s.Ahead, out.Step, out.Done, out.Total, time.Since(*out.StepStartedAt).Seconds())
	}
	return &out
}

// secondsLeft is what is left of the whole film: of the step under way, what its count says (or its forecast less what has gone by), and the
// forecast of those after it. It is not known when the step has no count and has gone past its forecast.
func secondsLeft(ahead map[string]float64, step string, done, total int, gone float64) *int {
	at := slices.Index(filmSteps, step)
	if at < 0 {
		return nil
	}
	now := ahead[step] - gone
	// a count says more than a forecast once a part of the step is done
	if total > 0 && done >= 10 && done < total {
		now = gone * float64(total-done) / float64(done)
	}
	if now <= 0 {
		return nil
	}
	for _, later := range filmSteps[at+1:] {
		now += ahead[later]
	}
	n := int(math.Ceil(now))
	return &n
}

// filmStateOfPiece is the state of a piece as its film makes it: running while it is made and failed when it failed and nothing was drawn
// since; "" leaves it to the run of the piece.
func (h *Handler) filmStateOfPiece(info *pieceInfo) (state, message string) {
	if info.Look == "" && info.FromFilm == "" {
		return "", ""
	}
	s, ok := h.filmStateOf(info.ID)
	switch {
	case !ok:
		return "", ""
	case s.working():
		return pieceRunning, ""
	case s.Step == filmFailed && (info.RunID == s.RunBefore || info.RunID == s.RunID):
		return pieceFailed, s.Error
	}
	return "", ""
}

// FilmRequest is the body of POST /api/music-motion/pieces/{id}/film.
type FilmRequest struct {
	// Listen hears the words of the song when they were not heard; true when it is not said.
	Listen   *bool  `json:"listen,omitempty"`
	Model    string `json:"model,omitempty"`
	Provider string `json:"provider,omitempty"`
}

// filmWork is what one job has to do.
type filmWork struct {
	info  *pieceInfo
	req   FilmRequest
	state filmState
	// writer is the model that plans; nil leaves the plan of the fixed rule.
	writer motion.Writer
	// plan is what is to be drawn, as far as it is known: the fixed rule's until the model has planned. song is how long the song is; share how
	// much of the film is to be drawn, from 0 to 1.
	plan          looks.Plan
	song          float64
	share         float64
	listen, think bool
}

// POST /api/music-motion/pieces/{id}/film
func (h *Handler) handleFilmPost(w http.ResponseWriter, r *http.Request) {
	info, plan, ok := h.filmFromPath(w, r)
	if !ok || h.refuseIfRendering(w, info) {
		return
	}
	var req FilmRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	req.Model, req.Provider = strings.TrimSpace(req.Model), strings.TrimSpace(req.Provider)
	if req.Provider != "" {
		if err := llm.Check(settings.TaskMotionGraphics, req.Provider); err != nil && api.WriteRoutingError(w, err) {
			return
		}
	}
	if err := h.checkModel(r.Context(), req.Provider, req.Model); err != nil {
		api.Refuse(w, "%v", err)
		return
	}
	if _, err := h.ws.MotionBrowserFor(); err != nil {
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "there is no Chrome or Chromium to draw the film: "+err.Error())
		return
	}
	if _, ok := h.pieceSong(w, info); !ok {
		return
	}
	m, okMap := h.pieceMap(info.ID)
	if !okMap {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, "the piece has lost its song map")
		return
	}
	// a film already drawn is not planned again by asking for it: that is asked of its plan
	var writer motion.Writer
	if byRuleOnly(plan) && !h.hasVideo(info) && info.VersionOf == nil { // the plan of a version is that of its film
		got, status, msg := h.planner(motion.WithModel(llm.WithProvider(r.Context(), req.Provider), req.Model))
		if got == nil && status != http.StatusServiceUnavailable { // with no assistant the rule's plan is drawn
			api.WriteError(w, status, api.CodeConflict, msg)
			return
		}
		writer = got
	}
	ctx, cancel := context.WithTimeout(context.Background(), draftTimeout*time.Duration(len(plan.Scenes)+4)) // the drawing is the long part
	if !h.proposals.start(info.ID, cancel) {
		cancel()
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "a proposal or the film of this piece is still being made: wait for it")
		return
	}
	before, _ := h.filmStateOf(info.ID)
	work := &filmWork{info: info, req: req, writer: writer, plan: plan, song: m.Duration, think: writer != nil,
		share: h.shareToDraw(info, plan, before.Drawn),
		// a version keeps the words of its film, unless hearing them is asked
		listen: (req.Listen == nil && info.VersionOf == nil || req.Listen != nil && *req.Listen) && !h.wordsHeard(info, m)}
	if work.listen || work.think {
		work.share = 1
	}
	now := time.Now().UTC()
	first := musicmotion.FilmDraw
	switch {
	case work.listen:
		first = musicmotion.FilmHear
	case work.think:
		first = musicmotion.FilmThink
	}
	work.state = filmState{FilmStatus: FilmStatus{Step: first, Notes: []string{}, StartedAt: now, StepStartedAt: &now}, RunBefore: info.RunID, Drawn: before.Drawn}
	work.state.Ahead = h.forecast(work, first)
	api.WriteJSON(w, http.StatusAccepted, h.launchFilm(ctx, cancel, work))
}

// launchFilm starts the job of a film, whose piece is already kept busy, and gives the piece as it starts.
func (h *Handler) launchFilm(ctx context.Context, cancel context.CancelFunc, work *filmWork) PieceView {
	id := work.info.ID
	job := &filmJob{cancel: cancel, done: make(chan struct{})}
	h.films.add(id, job)
	h.saveFilmState(id, work.state)
	view := h.pieceViewOf(work.info, true)
	h.drafts.wg.Add(1)
	go func() {
		defer h.drafts.wg.Done()
		defer close(job.done)
		defer cancel()
		h.makeFilm(ctx, work, job)
	}()
	return view
}

// DELETE /api/music-motion/pieces/{id}/film: what is done stays.
func (h *Handler) handleFilmDelete(w http.ResponseWriter, r *http.Request) {
	info, ok := h.pieceFromPath(w, r)
	if !ok {
		return
	}
	if info.FromFilm == "" { // a copy of a film draws its video as a film does, and is stopped the same way
		if info, _, ok = h.filmFromPath(w, r); !ok {
			return
		}
	}
	if job, running := h.films.get(info.ID); running {
		job.cancel()
		select {
		case <-job.done:
		case <-time.After(filmStopWait):
		case <-r.Context().Done():
		}
		if fresh, ok := h.readPiece(info.ID); ok {
			info = fresh
		}
	}
	api.WriteJSON(w, http.StatusAccepted, h.pieceViewOf(info, true))
}

// wordsHeard says whether the words of the piece need no hearing: they were heard, or its song has none.
func (h *Handler) wordsHeard(info *pieceInfo, m songmap.Map) bool {
	if slices.ContainsFunc(m.Words, func(w songmap.Word) bool { return w.Heard }) {
		return true
	}
	if info.CutSong && len(m.Words) == 0 { // a part of a song where nobody sings
		return true
	}
	if info.Project == "" {
		return false
	}
	song, _, err := h.ws.SongOf(info.Project, info.TrackID, info.Variant)
	return err == nil && song.Instrumental
}

// forecast is how long each step from the given one will take on this machine.
func (h *Handler) forecast(work *filmWork, from string) map[string]float64 {
	info, st := work.info, h.ws.Store()
	out := map[string]float64{}
	for _, step := range filmSteps[max(slices.Index(filmSteps, from), 0):] {
		seconds := work.uncorrected(step) * musicmotion.FilmFactor(st, info.Look, step)
		switch {
		case step == musicmotion.FilmHear && !work.listen, step == musicmotion.FilmThink && !work.think:
			seconds = 0
		case step == musicmotion.FilmDraw:
			seconds *= work.share
		}
		out[step] = seconds
	}
	return out
}

// uncorrected is the forecast of one step of the job before what this machine has taken is told.
func (w *filmWork) uncorrected(step string) float64 {
	info := w.info
	if step == musicmotion.FilmDraw {
		return musicmotion.FilmDrawSeconds(info.Look, w.plan, w.song, info.Width, info.Height, info.FPS)
	}
	return musicmotion.FilmStepSeconds(info.Look, step, w.song, info.Width, info.Height, info.FPS)
}

// drawnOf is what a video is drawn from, scene by scene: its look and what the plan says.
func drawnOf(look string, plan looks.Plan) []string {
	out := make([]string, len(plan.Scenes))
	letter := "" // what is chosen of the letter of the whole film is drawn in every scene
	if !plan.Lettered() || plan.Lettering != nil {
		raw, _ := json.Marshal(plan.Lettering)
		letter = fmt.Sprint(":", plan.Lettered(), string(raw))
	}
	for i, s := range plan.Scenes {
		out[i] = look + ":" + musicmotion.PlanFingerprint(s) + letter
	}
	return out
}

// shareToDraw is how much of the film is to be drawn, from 0 to 1: all of it with no video or none known of what it was drawn from; else what
// changed, each scene with those beside it. Putting the film together takes a little however much is kept.
func (h *Handler) shareToDraw(info *pieceInfo, plan looks.Plan, drawn []string) float64 {
	now := drawnOf(info.Look, plan)
	if !h.hasVideo(info) || len(drawn) != len(now) || len(now) == 0 {
		return 1
	}
	changed := 0
	for i := range now {
		if now[i] != drawn[i] {
			changed++
		}
	}
	return max(0.05, min(1, 3*float64(changed)/float64(len(now))))
}

// hasVideo says whether the piece has been drawn to the end.
func (h *Handler) hasVideo(info *pieceInfo) bool {
	fi, err := os.Stat(filepath.Join(h.pieceDir(info.ID), "out", info.ID+".mp4"))
	return err == nil && fi.Mode().IsRegular()
}

// makeFilm does the steps of a job and keeps how it ends.
func (h *Handler) makeFilm(ctx context.Context, work *filmWork, job *filmJob) {
	id := work.info.ID
	// The end is kept before the piece is free: a request that comes in between must not find a film that reads as under way, nor lose its own
	// state to this one.
	end := func(step, msg string) {
		if _, there := h.readPiece(id); there { // nothing is written again for one deleted while it was being made
			now := time.Now().UTC()
			work.state.Step, work.state.Error, work.state.FinishedAt, work.state.StepStartedAt, work.state.Ahead = step, msg, &now, nil, nil
			h.saveFilmState(id, work.state)
		}
		h.proposals.end(id)
		h.films.remove(id, job)
	}
	defer func() {
		if rec := recover(); rec != nil {
			end(filmFailed, fmt.Sprintf("the film broke: %v", rec))
		}
	}()

	err := h.filmStepsOf(ctx, work)
	switch {
	case errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled):
		end(filmCancelled, "")
	case err != nil:
		end(filmFailed, err.Error())
	default:
		end(filmDone, "")
	}
}

// begin says the job is at another step.
func (h *Handler) begin(ctx context.Context, work *filmWork, step string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	now := time.Now().UTC()
	work.state.Step, work.state.StepStartedAt, work.state.Ahead = step, &now, h.forecast(work, step)
	h.saveFilmState(work.info.ID, work.state)
	return nil
}

// measured keeps what a whole step took, against its forecast with nothing corrected.
func (h *Handler) measured(work *filmWork, step string, started time.Time) {
	_ = musicmotion.RecordFilmStep(h.ws.Store(), work.info.Look, step, work.uncorrected(step), time.Since(started).Seconds())
}

func (h *Handler) filmStepsOf(ctx context.Context, work *filmWork) error {
	id := work.info.ID
	if work.listen {
		if err := h.begin(ctx, work, musicmotion.FilmHear); err != nil {
			return err
		}
		started := time.Now()
		heard, said, err := h.listenToPiece(ctx, work.info)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			work.state.add(oneNote(FilmNoteWordsNotHeard, fmt.Sprintf("the words were not heard: %v; the times of the words are estimated", err),
				map[string]any{"error": err.Error()}))
		default:
			work.state.add(said)
			if heard {
				h.measured(work, musicmotion.FilmHear, started)
			}
		}
	}
	plan, has := musicmotion.LoadFilmPlan(h.place(id))
	if !has {
		return errors.New("the piece has lost its film plan")
	}
	if work.think {
		if err := h.begin(ctx, work, musicmotion.FilmThink); err != nil {
			return err
		}
		started := time.Now()
		if err := h.planFilm(ctx, work.writer, work.info, plan, false); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			work.state.add(oneNote(FilmNotePlanByRule, fmt.Sprintf("the film was not planned by the model, and keeps the plan of the rule: %v", err),
				map[string]any{"error": err.Error()}))
		} else {
			h.measured(work, musicmotion.FilmThink, started)
		}
		if plan, has = musicmotion.LoadFilmPlan(h.place(id)); !has {
			return errors.New("the piece has lost its film plan")
		}
	}
	work.plan = plan
	if err := h.begin(ctx, work, musicmotion.FilmDraw); err != nil {
		return err
	}
	if err := h.drawFilm(ctx, work); err != nil {
		return err
	}
	work.state.Drawn = drawnOf(work.info.Look, plan)
	return nil
}

// drawFilm launches the render of the piece and waits for it.
func (h *Handler) drawFilm(ctx context.Context, work *filmWork) error {
	info, ok := h.readPiece(work.info.ID) // what the steps before kept
	if !ok {
		return errors.New("the piece is not there any more")
	}
	first := info.Renders == 0
	started := time.Now()
	ans, problem := h.drawPiece(ctx, info)
	if problem != nil {
		return errors.New(problem.msg)
	}
	work.state.RunID = ans.RunID
	h.saveFilmState(info.ID, work.state)
	tick := time.NewTicker(filmDrawEvery)
	defer tick.Stop()
	for {
		run, err := h.ws.RunRecord(ans.RunID)
		if err != nil {
			return fmt.Errorf("the render is not in the history any more: %w", err)
		}
		switch h.stateOfRender(info, run) {
		case pieceDone:
			if first && work.share == 1 { // a whole film says how fast this machine is
				h.measured(work, musicmotion.FilmDraw, started)
			}
			return nil
		case pieceFailed:
			if _, msg := generation.StateOf(run); msg == "cancelled" {
				return context.Canceled
			} else {
				return fmt.Errorf("the video was not drawn: %s", cmp.Or(msg, "it is not there"))
			}
		}
		select {
		case <-ctx.Done():
			_, _ = h.ws.CancelRun(ans.RunID)
			return ctx.Err()
		case <-tick.C:
		}
	}
}
