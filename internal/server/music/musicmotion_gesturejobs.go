package music

// musicmotion_gesturejobs.go: a movement of the figure asked for with a sentence (add-written-gestures D7): one job at a time understands the
// sentence, has the engine make one to three attempts and draws each as a short picture in the look. Nothing is kept until the person keeps it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/platform/sched"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/quality"
	"veritmo/internal/server/api"
	"veritmo/internal/video/motion"
)

const (
	gestureSeconds = 5  // what a movement lasts when nothing is said
	gestureShort   = 2  // and the shortest and longest asked for
	gestureLong    = 10 //
	gestureTakes   = 3
	gestureSay     = 500 // the longest sentence, in letters
	gestureFor     = 24 * time.Hour
	gesturePicture = 8 // moments a second of the picture of an attempt
	// otherSeed is what is added to a seed to make again an attempt that came out wrong.
	otherSeed = 100003
)

// gestureSeeds are those of the trial, far apart.
var gestureSeeds = [gestureTakes]uint64{11, 4242, 90210}

// The states of a job and of each attempt.
const (
	gestureUnderstanding = "understanding"
	gestureWaiting       = "waiting" // for the graphics card
	gestureMaking        = "making"
	gestureDrawing       = "drawing" // the movements are made and their pictures are not
	gestureDone          = "done"
	gestureFailed        = "failed"
	gestureCancelled     = "cancelled"

	attemptMaking  = "making"
	attemptAgain   = "again" // it came out wrong and is being made once more
	attemptDrawing = "drawing"
	attemptReady   = "ready"
)

// GestureRequest is the body of POST /api/music-motion/gestures.
type GestureRequest struct {
	Say string `json:"say"`
	// Understood is what was understood as the person corrected it, in their language: it is translated as it stands for the model.
	Understood string  `json:"understood,omitempty"`
	Seconds    float64 `json:"seconds,omitempty"`
	Look       string  `json:"look"`
	Takes      int     `json:"takes,omitempty"`
	Model      string  `json:"model,omitempty"`
	Provider   string  `json:"provider,omitempty"`
}

// GestureUnderstood is the request as it was understood.
type GestureUnderstood struct {
	// EN is what the motion model is asked and You the same for the person to read and correct.
	EN  string `json:"en"`
	You string `json:"you"`
}

// GestureAttempt is one of the movements made.
type GestureAttempt struct {
	N     int    `json:"n"`
	Seed  uint64 `json:"seed"`
	State string `json:"state"`
	// Preview is where its short silent picture is, once drawn. An attempt can be kept from the moment it is made, with or without it.
	Preview string `json:"preview,omitempty"`
	// Wrong says what is still wrong with one that was made again and came out wrong again.
	Wrong string `json:"wrong,omitempty"`
}

// GestureJob is a request for a movement and how it goes.
type GestureJob struct {
	ID    string `json:"id"`
	State string `json:"state"`
	Say   string `json:"say"`
	Look  string `json:"look"`
	// Seconds is how long the movement lasts.
	Seconds    float64            `json:"seconds"`
	Understood *GestureUnderstood `json:"understood,omitempty"`
	// AsWritten says that the sentence went to the model as written, with nobody to translate it.
	AsWritten bool `json:"as_written,omitempty"`
	// There are movements of the look that do what is said, or use what is named: they are offered before the new ones.
	There []looks.Movement `json:"there"`
	// Without are the things the sentence names that the new movement is made without.
	Without  []string         `json:"without"`
	Attempts []GestureAttempt `json:"attempts"`
	// Slower says that the engine does not fit the card and takes longer.
	Slower      bool       `json:"slower,omitempty"`
	SecondsLeft *int       `json:"seconds_left,omitempty"`
	Error       string     `json:"error,omitempty"`
	Notes       []string   `json:"notes"`
	StartedAt   time.Time  `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
}

// working says the job has not ended.
func (j GestureJob) working() bool {
	return j.State != gestureDone && j.State != gestureFailed && j.State != gestureCancelled
}

// gestureJob is a job with what it takes to keep its attempts. Its view and its motions are guarded by gestureJobs.mu.
type gestureJob struct {
	GestureJob
	made   map[int]gestures.Movement // by the number of the attempt
	dir    string
	cancel context.CancelFunc
	done   chan struct{}
	ends   time.Time // when the whole job is expected to end; zero while it is not known
	forget *time.Timer
}

// gestureJobs are the jobs of the last day: at most one of them working.
type gestureJobs struct {
	mu   sync.Mutex
	jobs map[string]*gestureJob
}

// view is the job as it is now. The lock is held.
func (j *gestureJob) view() GestureJob {
	out := j.GestureJob
	out.Attempts = slices.Clone(j.Attempts)
	out.Notes = slices.Clone(j.Notes)
	if left := int(math.Ceil(time.Until(j.ends).Seconds())); out.working() && !j.ends.IsZero() && left > 0 {
		out.SecondsLeft = &left
	}
	return out
}

// change changes a job under its lock.
func (h *Handler) changeGesture(j *gestureJob, change func()) {
	h.gestures.mu.Lock()
	defer h.gestures.mu.Unlock()
	change()
}

// engine is the engine of this machine and what of it is missing.
func (h *Handler) engine() (gestures.Engine, []string) {
	if h.gestureEngine != nil {
		return h.gestureEngine()
	}
	var missing []string
	program := func(name string) string {
		path, err := h.host.LookPath(name)
		if err != nil {
			missing = append(missing, "the program "+name+" (bash scripts/build-kimodo.sh)")
		}
		return path
	}
	model := func(name string) string {
		path := filepath.Join("models", "gestures", name)
		if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
			missing = append(missing, path+" (Settings, once its licence is accepted)")
		}
		return path
	}
	e := gestures.Engine{Generate: program("kmd-generate"), Encode: program("kmd-encode"), Embedded: program("kimodo-embedded"),
		MotionModel: model("kimodo-soma-rp-v1.1-f32.gguf"), TextModel: model("Llama-3-Kimodo-Q8_0.gguf"), Card: h.gestureCard}
	model("tokenizer.gguf")
	return e, missing
}

// gestureCard is the card with most memory free. Its index is only said with several: with one, the engine takes the card there is, and the number
// nvidia-smi gives a card is not always the one Vulkan gives it where the processor has graphics of its own.
func (h *Handler) gestureCard(context.Context) gestures.Card {
	gpus, err := h.ws.QueryGPUs()
	if err != nil || len(gpus) == 0 {
		return gestures.Card{Use: true} // another make of card: tried, and left for the processor if it does not fit
	}
	best := gpus[0]
	for _, g := range gpus[1:] {
		if g.FreeVRAMMB > best.FreeVRAMMB {
			best = g
		}
	}
	card := gestures.Card{Use: true, FreeMB: best.FreeVRAMMB}
	if len(gpus) > 1 {
		card.Index = strconv.Itoa(best.Index)
	}
	return card
}

// POST /api/music-motion/gestures
func (h *Handler) handleGesturePost(w http.ResponseWriter, r *http.Request) {
	var req GestureRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	req.Say, req.Understood = strings.TrimSpace(req.Say), strings.TrimSpace(req.Understood)
	req.Model, req.Provider = strings.TrimSpace(req.Model), strings.TrimSpace(req.Provider)
	switch {
	case req.Say == "" || utf8.RuneCountInString(req.Say) > gestureSay || utf8.RuneCountInString(req.Understood) > gestureSay:
		api.Refuse(w, "say what the figure does, in up to %d characters", gestureSay)
		return
	case looks.Kits[req.Look].Script == "":
		api.Refuse(w, "there is no look %q: %s", req.Look, lookNames())
		return
	case req.Takes < 0 || req.Takes > gestureTakes:
		api.Refuse(w, "from 1 to %d attempts are made", gestureTakes)
		return
	}
	if req.Takes == 0 {
		req.Takes = gestureTakes
	}
	if req.Seconds <= 0 {
		req.Seconds = gestureSeconds
	}
	req.Seconds = max(gestureShort, min(gestureLong, req.Seconds))
	if req.Provider != "" {
		if err := llm.Check(settings.TaskMotionGraphics, req.Provider); err != nil && api.WriteRoutingError(w, err) {
			return
		}
	}
	if err := h.checkModel(r.Context(), req.Provider, req.Model); err != nil {
		api.Refuse(w, "%v", err)
		return
	}
	engine, missing := h.engine()
	if len(missing) > 0 {
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "movements cannot be written here: missing "+strings.Join(missing, ", "))
		return
	}
	var browser motion.Browser
	if h.gesturePicture == nil {
		var err error
		if browser, err = h.ws.MotionBrowserFor(); err != nil {
			api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "there is no Chrome or Chromium to draw the attempts: "+err.Error())
			return
		}
	}
	dir, err := os.MkdirTemp("", "veritmo-gesture-*")
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour) // on the processor it is minutes
	job := &gestureJob{dir: dir, cancel: cancel, done: make(chan struct{}), made: map[int]gestures.Movement{}, GestureJob: GestureJob{
		ID: gestures.NewID(), State: gestureUnderstanding, Say: req.Say, Look: req.Look, Seconds: req.Seconds, There: []looks.Movement{}, Without: []string{},
		Attempts: []GestureAttempt{}, Notes: []string{}, StartedAt: time.Now().UTC()}}
	for n := 1; n <= req.Takes; n++ {
		job.Attempts = append(job.Attempts, GestureAttempt{N: n, Seed: gestureSeeds[n-1], State: attemptMaking})
	}

	h.gestures.mu.Lock()
	for _, other := range h.gestures.jobs {
		if other.working() {
			h.gestures.mu.Unlock()
			cancel()
			_ = os.RemoveAll(dir)
			api.WriteError(w, http.StatusConflict, api.CodeConflict, "another movement is being made: wait for it or stop it (job "+other.ID+")")
			return
		}
	}
	if h.gestures.jobs == nil {
		h.gestures.jobs = map[string]*gestureJob{}
	}
	h.gestures.jobs[job.ID] = job
	view := job.view()
	h.gestures.mu.Unlock()

	go func() {
		defer close(job.done)
		defer cancel()
		h.makeGesture(ctx, job, engine, browser.Path, req)
	}()
	api.WriteJSON(w, http.StatusAccepted, view)
}

// gestureAsker is the assistant that understands the sentence; nil with none. It is asked with the turn of the card taken, so it does not wait
// for runs as the other requests of a model do.
func (h *Handler) gestureAsker(ctx context.Context) looks.Asker {
	if llm.Check(settings.TaskMotionGraphics, llm.ProviderFrom(ctx)) != nil {
		return nil
	}
	newWriter := h.host.MotionWriter()
	if newWriter == nil {
		newWriter = motion.NewWriter
	}
	writer, _, err := newWriter(ctx)
	if err != nil {
		return nil
	}
	return writerAsker{writer}
}

// localModels lets go of the models Ollama holds on this machine, so that the engine has the memory. Another machine's memory is not ours to free.
func localModels(ctx context.Context) {
	if host := settings.OllamaURL(); !settings.Remote(host) {
		_, _ = quality.UnloadAll(ctx, host)
	}
}

// makeGesture does a job and keeps how it ends.
func (h *Handler) makeGesture(ctx context.Context, job *gestureJob, engine gestures.Engine, browser string, req GestureRequest) {
	err := func() (err error) {
		defer func() {
			if rec := recover(); rec != nil {
				err = fmt.Errorf("the job broke: %v", rec)
			}
		}()
		return h.gestureSteps(ctx, job, engine, browser, req)
	}()
	h.changeGesture(job, func() {
		now := time.Now().UTC()
		job.FinishedAt, job.ends = &now, time.Time{}
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			job.State = gestureCancelled
		case err != nil:
			job.State, job.Error = gestureFailed, err.Error()
		default:
			job.State = gestureDone
		}
		// what was not made is not there to show; what was made can be kept
		job.Attempts = slices.DeleteFunc(job.Attempts, func(a GestureAttempt) bool { _, made := job.made[a.N]; return !made })
		for i := range job.Attempts {
			if job.Attempts[i].State != attemptReady {
				job.Attempts[i].State = attemptReady
			}
		}
		job.forget = time.AfterFunc(gestureFor, func() { h.forgetGesture(job.ID) })
	})
}

func (h *Handler) gestureSteps(ctx context.Context, job *gestureJob, engine gestures.Engine, browser string, req GestureRequest) error {
	state := func(s string) { h.changeGesture(job, func() { job.State = s }) }
	ctx = motion.WithModel(llm.WithProvider(ctx, req.Provider), req.Model)

	// the card is this job's from before the assistant answers until the engine ends
	state(gestureWaiting)
	release, err := sched.GPU.Exclusive(ctx, "a written movement")
	if err != nil {
		return err
	}
	release = sync.OnceFunc(release)
	defer release()

	state(gestureUnderstanding)
	meaning, err := gestures.Mean(ctx, h.gestureAsker(ctx), req.Say, req.Understood)
	if err != nil {
		return err
	}
	h.changeGesture(job, func() {
		job.Understood, job.AsWritten = &GestureUnderstood{EN: meaning.EN, You: meaning.You}, meaning.AsWritten
		for _, m := range meaning.There {
			m.Preview = "/api/music-motion/looks/" + job.Look + "/gestures/" + m.Name + "/preview"
			job.There = append(job.There, m)
		}
		job.Without = append(job.Without, meaning.Without...)
		if meaning.AsWritten {
			why := "there is no assistant"
			if meaning.Why != "" {
				why = meaning.Why
			}
			job.Notes = append(job.Notes, "the sentence goes to the model as written, which reads English: "+why)
		}
	})
	localModels(ctx)

	// each picture is drawn while the engine makes the next movement
	pictures := make(chan int, 2*gestureTakes)
	drawn := make(chan struct{})
	go func() {
		defer close(drawn)
		for n := range pictures {
			h.drawAttempt(ctx, job, browser, n)
		}
	}()
	err = h.makeAttempts(ctx, job, engine, meaning.EN, pictures)
	release()
	close(pictures)
	if err == nil {
		state(gestureDrawing)
	}
	<-drawn
	return err
}

// gestureForecast is what the attempts take in a place, in seconds, with nothing corrected: measured on a card of 16 GB for the two places on it;
// on the processor it is a guess that the measures correct.
func gestureForecast(place gestures.Place, attempts int, seconds float64) float64 {
	load, each := 6.0, 1.0
	switch place {
	case gestures.EncoderOnProcessor:
		load = 11
	case gestures.OnProcessor:
		load, each = 60, 10
	}
	return load + float64(attempts)*seconds*each
}

// drawForecast is what the picture of an attempt takes, in seconds.
func drawForecast(look string, seconds float64) float64 {
	switch look {
	case looks.Miniature:
		return 1 + 0.7*seconds
	case looks.Comic: // its filters are drawn again in each frame: measured 7 s for 3 s of movement and 18 s for 8 s
		return 1 + 2.2*seconds
	}
	return 1 + 0.55*seconds
}

// makeAttempts has the engine make the movements of a job; one that comes out wrong is made once more with another seed.
func (h *Handler) makeAttempts(ctx context.Context, job *gestureJob, engine gestures.Engine, en string, pictures chan<- int) error {
	st := h.ws.Store()
	frames := int(math.Round(job.Seconds * gestures.MotionFPS))
	var again []int // the numbers of the attempts to make once more
	round := func(numbers []int, seeds []uint64, second bool) error {
		var place gestures.Place
		var started time.Time
		var forecast float64
		h.changeGesture(job, func() { job.State = gestureMaking })
		var failed error
		dir := filepath.Join(job.dir, fmt.Sprintf("run-%t", second))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		_, err := engine.Make(ctx, gestures.Request{Sentence: en, Frames: frames, Seeds: seeds, Dir: dir,
			Placed: func(p gestures.Place) {
				place, started = p, time.Now()
				forecast = gestureForecast(p, len(seeds), job.Seconds)
				expected := forecast * musicmotion.FilmFactor(st, "gesture", string(p))
				h.changeGesture(job, func() {
					job.Slower = p.Slower()
					job.ends = started.Add(time.Duration((expected + drawForecast(job.Look, job.Seconds)) * float64(time.Second)))
				})
			},
			Made: func(i int, m gestures.Motion) {
				n := numbers[i]
				take, measures, err := gestures.Fit(m)
				if err != nil {
					failed = err
					return
				}
				wrong := measures.Wrong(en)
				if wrong != "" && !second {
					again = append(again, n)
					h.changeGesture(job, func() { job.Attempts[n-1].State = attemptAgain })
					return
				}
				h.changeGesture(job, func() {
					job.made[n] = gestures.Movement{Say: job.Say, EN: job.Understood.EN, You: job.Understood.You, Seed: seeds[i], Motion: m, Take: take}
					a := &job.Attempts[n-1]
					a.Seed, a.State, a.Wrong = seeds[i], attemptDrawing, wrong
				})
				pictures <- n
			}})
		if err == nil {
			err = failed
		}
		if err == nil && forecast > 0 {
			_ = musicmotion.RecordFilmStep(st, "gesture", string(place), forecast, time.Since(started).Seconds())
		}
		return err
	}
	var numbers []int
	var seeds []uint64
	h.changeGesture(job, func() {
		for _, a := range job.Attempts {
			numbers, seeds = append(numbers, a.N), append(seeds, a.Seed)
		}
	})
	if err := round(numbers, seeds, false); err != nil || len(again) == 0 {
		return err
	}
	numbers, again = again, nil
	seeds = seeds[:0]
	for _, n := range numbers {
		seeds = append(seeds, gestureSeeds[n-1]+otherSeed)
	}
	return round(numbers, seeds, true)
}

func (h *Handler) attemptPicture(job *gestureJob, n int) string {
	return filepath.Join(job.dir, fmt.Sprintf("attempt-%d.mp4", n))
}

// drawAttempt draws the picture of an attempt. One that cannot be drawn stays without it, and says why.
func (h *Handler) drawAttempt(ctx context.Context, job *gestureJob, browser string, n int) {
	var move looks.Move
	h.changeGesture(job, func() { move = job.made[n].Move() })
	draw := h.gesturePicture
	if draw == nil {
		draw = func(ctx context.Context, p motion.Page, out string) error { return drawMovement(ctx, browser, p, out) }
	}
	page, err := looks.MovePage(job.Look, move, job.Seconds)
	if err == nil {
		err = draw(ctx, page, h.attemptPicture(job, n))
	}
	h.changeGesture(job, func() {
		for i := range job.Attempts {
			if a := &job.Attempts[i]; a.N == n {
				a.State = attemptReady
				switch {
				case err == nil:
					a.Preview = fmt.Sprintf("/api/music-motion/gestures/jobs/%s/attempts/%d/preview", job.ID, n)
				case ctx.Err() == nil:
					job.Notes = append(job.Notes, fmt.Sprintf("attempt %d could not be drawn: %v", n, err))
				}
			}
		}
	})
}

// drawMovement writes the short silent picture of the page of a movement: drawn quick and made small.
func drawMovement(ctx context.Context, browser string, page motion.Page, out string) error {
	drawn := out + ".large.mp4"
	defer os.Remove(drawn)
	if _, _, err := motion.Render(ctx, motion.Job{Page: page, FPS: gesturePicture, Browser: browser, Out: drawn, Limits: motion.Limits{Frame: 2 * time.Minute}}); err != nil {
		return err
	}
	said, err := exec.CommandContext(ctx, "ffmpeg", "-y", "-loglevel", "error", "-i", drawn, "-vf", "scale=384:216", "-an", "-c:v", "libx264", "-crf", "26",
		"-pix_fmt", "yuv420p", "-movflags", "+faststart", out).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, said)
	}
	return nil
}

// gestureFromPath is the job of the path.
func (h *Handler) gestureFromPath(w http.ResponseWriter, r *http.Request) (*gestureJob, bool) {
	h.gestures.mu.Lock()
	job, ok := h.gestures.jobs[r.PathValue("id")]
	h.gestures.mu.Unlock()
	if !ok {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "there is no such job: what was not kept goes away after a day or when the server stops")
	}
	return job, ok
}

// GET /api/music-motion/gestures/jobs/{id}
func (h *Handler) handleGestureJob(w http.ResponseWriter, r *http.Request) {
	job, ok := h.gestureFromPath(w, r)
	if !ok {
		return
	}
	h.gestures.mu.Lock()
	view := job.view()
	h.gestures.mu.Unlock()
	api.WriteJSON(w, http.StatusOK, view)
}

// forgetGesture drops a job that ended, and its attempts.
func (h *Handler) forgetGesture(id string) {
	h.gestures.mu.Lock()
	job, ok := h.gestures.jobs[id]
	if ok && !job.working() {
		delete(h.gestures.jobs, id)
	} else {
		ok = false
	}
	h.gestures.mu.Unlock()
	if ok {
		if job.forget != nil {
			job.forget.Stop()
		}
		_ = os.RemoveAll(job.dir)
	}
}

// DELETE /api/music-motion/gestures/jobs/{id} stops a job that works, and what it made can still be kept; of one that ended it forgets the attempts.
func (h *Handler) handleGestureJobDelete(w http.ResponseWriter, r *http.Request) {
	job, ok := h.gestureFromPath(w, r)
	if !ok {
		return
	}
	h.gestures.mu.Lock()
	working := job.working()
	h.gestures.mu.Unlock()
	if !working {
		h.forgetGesture(job.ID)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	job.cancel()
	select {
	case <-job.done:
	case <-time.After(filmStopWait):
	case <-r.Context().Done():
	}
	h.gestures.mu.Lock()
	view := job.view()
	h.gestures.mu.Unlock()
	api.WriteJSON(w, http.StatusOK, view)
}

// attemptFromPath is an attempt made of the job of the path.
func (h *Handler) attemptFromPath(w http.ResponseWriter, r *http.Request) (*gestureJob, int, gestures.Movement, bool) {
	job, ok := h.gestureFromPath(w, r)
	if !ok {
		return nil, 0, gestures.Movement{}, false
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	h.gestures.mu.Lock()
	m, made := job.made[n]
	h.gestures.mu.Unlock()
	if err != nil || !made {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "there is no such attempt")
		return nil, 0, gestures.Movement{}, false
	}
	return job, n, m, true
}

// GET /api/music-motion/gestures/jobs/{id}/attempts/{n}/preview
func (h *Handler) handleGesturePreview(w http.ResponseWriter, r *http.Request) {
	job, n, _, ok := h.attemptFromPath(w, r)
	if !ok {
		return
	}
	h.gestures.mu.Lock()
	ready := slices.ContainsFunc(job.Attempts, func(a GestureAttempt) bool { return a.N == n && a.Preview != "" })
	h.gestures.mu.Unlock()
	if !ready {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "the attempt is not drawn")
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	http.ServeFile(w, r, h.attemptPicture(job, n))
}

// gestureTitle is the body that gives a movement its title.
type gestureTitle struct {
	Title string `json:"title"`
}

// POST /api/music-motion/gestures/jobs/{id}/attempts/{n}/keep
func (h *Handler) handleGestureKeep(w http.ResponseWriter, r *http.Request) {
	_, _, m, ok := h.attemptFromPath(w, r)
	if !ok {
		return
	}
	var req gestureTitle
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	m.Title = req.Title
	h.keepGesture(w, m)
}

func (h *Handler) keepGesture(w http.ResponseWriter, m gestures.Movement) {
	kept, err := h.movements().Keep(m)
	if err != nil {
		writeGestureError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusCreated, gestureView(kept))
}

func writeGestureError(w http.ResponseWriter, err error) {
	if errors.Is(err, gestures.ErrNotKept) {
		api.Refuse(w, "%v", err)
		return
	}
	api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
}

// GestureView is a movement the person keeps.
type GestureView struct {
	gestures.Movement
	// Does is what a scene of a film plan says to have the figure do it.
	Does string `json:"does"`
}

func gestureView(m gestures.Movement) GestureView { return GestureView{Movement: m, Does: m.Does()} }

// GestureList is what is kept, the newest first.
type GestureList struct {
	Gestures []GestureView `json:"gestures"`
}

// GET /api/music-motion/gestures
func (h *Handler) handleGestureList(w http.ResponseWriter, _ *http.Request) {
	all, err := h.movements().List()
	if err != nil {
		writeGestureError(w, err)
		return
	}
	out := GestureList{Gestures: []GestureView{}}
	for _, m := range all {
		out.Gestures = append(out.Gestures, gestureView(m))
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) keptFromPath(w http.ResponseWriter, r *http.Request) (gestures.Movement, bool) {
	id := r.PathValue("id")
	m, ok := h.movements().Get(id)
	if !ok || strings.Contains(id, ":") {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "there is no such movement")
		return gestures.Movement{}, false
	}
	return m, true
}

// GET /api/music-motion/gestures/kept/{id}
func (h *Handler) handleGestureGet(w http.ResponseWriter, r *http.Request) {
	if m, ok := h.keptFromPath(w, r); ok {
		api.WriteJSON(w, http.StatusOK, gestureView(m))
	}
}

// PATCH /api/music-motion/gestures/kept/{id}
func (h *Handler) handleGesturePatch(w http.ResponseWriter, r *http.Request) {
	m, ok := h.keptFromPath(w, r)
	if !ok {
		return
	}
	var req gestureTitle
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	renamed, found, err := h.movements().Rename(m.ID, req.Title)
	switch {
	case err != nil:
		writeGestureError(w, err)
	case !found:
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "there is no such movement")
	default:
		api.WriteJSON(w, http.StatusOK, gestureView(renamed))
	}
}

// DELETE /api/music-motion/gestures/kept/{id}: the films that do it keep their copy.
func (h *Handler) handleGestureDelete(w http.ResponseWriter, r *http.Request) {
	m, ok := h.keptFromPath(w, r)
	if !ok {
		return
	}
	if _, err := h.movements().Delete(m.ID); err != nil {
		writeGestureError(w, err)
		return
	}
	forgetPreviews(keptPreview(m.ID))
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/music-motion/gestures/kept/{id}/export
func (h *Handler) handleGestureExport(w http.ResponseWriter, r *http.Request) {
	m, ok := h.keptFromPath(w, r)
	if !ok {
		return
	}
	raw, err := gestures.Export(m)
	if err != nil {
		writeGestureError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="movement-`+m.ID+`.json"`)
	_, _ = w.Write(raw)
}

// POST /api/music-motion/gestures/import: the body is the file.
func (h *Handler) handleGestureImport(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, gestures.MaxFile+1))
	if err != nil {
		api.Refuse(w, "the file is larger than %d bytes", gestures.MaxFile)
		return
	}
	m, err := gestures.Import(raw)
	if err != nil {
		writeGestureError(w, err)
		return
	}
	h.keepGesture(w, m)
}

// stopGestures stops the job that works and drops the attempts of all: the server is stopping.
func (h *Handler) stopGestures() {
	h.gestures.mu.Lock()
	var all []*gestureJob
	for _, j := range h.gestures.jobs {
		all = append(all, j)
	}
	h.gestures.mu.Unlock()
	for _, j := range all {
		j.cancel()
		select {
		case <-j.done:
		case <-time.After(filmStopWait):
		}
		h.forgetGesture(j.ID)
	}
}

// Close ends what the family has running that would outlive the server.
func (h *Handler) Close() { h.stopGestures() }
