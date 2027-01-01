package pipeline

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/sched"
	"veritmo/internal/project/config"
)

// runState is what the scenes of one run share: the cache manifest (guarded
// by mu), the first failure, and the optional RAM budget.
type runState struct {
	mu       sync.Mutex
	stems    sync.Mutex // one separation at a time, and never the same twice
	emitter  *events.Emitter
	manifest *cache.Manifest
	budget   *sched.Budget
	first    error
}

// fail records and reports a scene failure. The first failure of the run
// emits the scene's error event and becomes the run's error; scenes stopped
// afterwards (their subprocesses were cancelled) still emit an error event
// so every phase_start stays paired, but say they were stopped, and the run
// keeps returning the first failure.
func (s *runState) fail(sceneID, msg string, cause ...error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.first == nil {
		s.first = failure(msg, cause)
		s.emitter.Fail(sceneID, msg, s.first)
		return s.first
	}
	s.emitter.Error(sceneID, fmt.Sprintf("stopped: %v", s.first))
	return s.first
}

// runError is the error a run returns once its scenes ended with err: the
// first reported failure when there is one.
func (s *runState) runError(err error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.first != nil {
		return s.first
	}
	return err
}

// reserve takes need bytes of the run's RAM budget before an sd phase
// starts, so the phase's duration does not include the wait. Without a
// budget (a run on 0 or 1 GPU) it is free. A cancelled wait returns the
// context error without an event: no phase had started.
func (s *runState) reserve(ctx context.Context, need int64) (release func(), err error) {
	if s.budget == nil {
		return func() {}, nil
	}
	return s.budget.Acquire(ctx, need)
}

// runScenes runs body for every scene; see runItems for the scheduling.
func runScenes(ctx context.Context, scenes []config.Scene, gpus []string, env []string, body func(ctx context.Context, idx int, scene config.Scene, env []string) error) error {
	return runItems(ctx, len(scenes), gpus, env, func(ctx context.Context, idx int, env []string) error {
		return body(ctx, idx, scenes[idx], env)
	})
}

// runItems runs body for items 0..n-1 (scenes, or tracks in music mode).
// With 0 or 1 GPU the items run one after another in project order with env,
// exactly as the sequential pipeline always has. With several GPUs one
// worker per GPU takes the next unprocessed item (in project order) as soon
// as it is free and runs it with that GPU as the only visible device, so a
// GPU never has two items at once. The first error cancels the items still
// running, no further item starts, and that error is returned after every
// worker has stopped.
func runItems(ctx context.Context, n int, gpus []string, env []string, body func(ctx context.Context, idx int, env []string) error) error {
	if len(gpus) <= 1 {
		for i := 0; i < n; i++ {
			if err := body(ctx, i, env); err != nil {
				return err
			}
		}
		return nil
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		next     int64 = -1
		once     sync.Once
		firstErr error
		wg       sync.WaitGroup
	)
	for _, gpu := range gpus {
		gpuEnv := append(append([]string(nil), env...), "CUDA_VISIBLE_DEVICES="+gpu)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				i := int(atomic.AddInt64(&next, 1))
				if i >= n {
					return
				}
				if err := body(ctx, i, gpuEnv); err != nil {
					once.Do(func() { firstErr = err; cancel() })
					return
				}
			}
		}()
	}
	wg.Wait()
	return firstErr
}

// modelBytes sums the sizes of the files that exist; a missing file counts
// as 0 (validation reports it elsewhere).
func modelBytes(base string, paths ...string) int64 {
	var total int64
	for _, p := range paths {
		if p == "" {
			continue
		}
		if fi, err := os.Stat(joinDir(base, p)); err == nil {
			total += fi.Size()
		}
	}
	return total
}

// renderFootprint is the total size of the model files an sd render loads.
func renderFootprint(cfg *config.Config, base string) int64 {
	if ms := cfg.Defaults.ModelSet; ms != nil {
		return modelBytes(base, ms.DiffusionModel, ms.LLM, ms.VAE)
	}
	return modelBytes(base, cfg.Defaults.Model)
}

// animateFootprint is the total size of the Wan files an animation loads,
// both experts included in the two-expert mode.
func animateFootprint(cfg *config.Config, base string) int64 {
	if a := cfg.Defaults.Animate; a != nil {
		if a.IsAnimateDiff() {
			return modelBytes(base, a.Checkpoint, a.MotionModule)
		}
		// The high-noise expert is "" for single-model projects and then
		// counts as 0, so their reservation is unchanged.
		if a.IsMiniMaxH3() {
			return modelBytes(base, append([]string{a.DiffusionModel, a.VAE, a.AudioVAE, a.LLM}, config.LoRAFiles(a.LoRAList())...)...)
		}
		if a.IsLTX() {
			return modelBytes(base, a.DiffusionModel, a.VAE, a.AudioVAE, a.LLM, a.Connectors)
		}
		return modelBytes(base, a.DiffusionModel, a.HighNoiseDiffusionModel, a.T5XXL, a.VAE)
	}
	return 0
}

// videoJob is what the three stages of a video scene pass on: the hashes, the cache decision, the artifact paths and
// the length of the scene (known after the probe).
type videoJob struct {
	idx                                         int
	scene                                       config.Scene
	audioHash, imageHash, clipHash, animateHash string
	renderW, renderH                            int
	animated                                    bool
	decision                                    cache.Decision
	durationSeconds                             float64
	wavPath, pngPath, mp4Path                   string
	animRawPath, animPath                       string
}

// overlapBlocker says why the stages of a video cannot overlap ("" when they can): with several GPUs the scenes are
// already shared out among workers, and a motion graphic or an overlay draws its page with a browser (and may ask a
// language model for it) that must not run next to a render.
func overlapBlocker(cfg *config.Config, gpus []string) string {
	if len(gpus) > 1 {
		return "more than one GPU is listed (each GPU already works on its own scene)"
	}
	for _, s := range cfg.Scenes {
		if s.IsMotionGraphic() || s.Overlay != nil {
			return fmt.Sprintf("scene %q draws a motion graphic or an overlay with a browser", s.ID)
		}
	}
	return ""
}

// runStaged runs the three stages of items 0..n-1 as a pipeline: prepare (CPU: narration, probe), gpu (the card) and
// finish (CPU: the clip). Each stage handles the items in project order and one at a time, so the card never has two
// phases at once; while the card works on item i, prepare may be up to `lookahead` items ahead and finish may be
// closing earlier ones. The first error cancels the rest, no further stage starts, and that error is returned after
// every stage has stopped. The results land where the stages put them (by item index), so the order of the output
// does not depend on the order phases finish in.
func runStaged[J any](ctx context.Context, n, lookahead int, env []string,
	prepare func(ctx context.Context, i int) (J, error),
	gpu func(ctx context.Context, job J, env []string) error,
	finish func(ctx context.Context, job J) error) error {
	if lookahead < 1 {
		lookahead = 1
	}
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		once     sync.Once
		firstErr error
		wg       sync.WaitGroup
	)
	fail := func(err error) { once.Do(func() { firstErr = err; cancel() }) }
	// lookahead scenes ahead of the card: one being prepared and lookahead-1 waiting.
	prepared := make(chan J, lookahead-1)
	drawn := make(chan J, 1)

	wg.Add(3)
	go func() {
		defer wg.Done()
		defer close(prepared)
		for i := 0; i < n && ctx.Err() == nil; i++ {
			job, err := prepare(ctx, i)
			if err != nil {
				fail(err)
				return
			}
			select {
			case prepared <- job:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		defer close(drawn)
		for job := range prepared {
			if ctx.Err() != nil {
				return
			}
			if err := gpu(ctx, job, env); err != nil {
				fail(err)
				return
			}
			select {
			case drawn <- job:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for job := range drawn {
			if ctx.Err() != nil {
				return
			}
			if err := finish(ctx, job); err != nil {
				fail(err)
				return
			}
		}
	}()
	wg.Wait()
	if firstErr == nil && parent.Err() != nil {
		return parent.Err()
	}
	return firstErr
}

// phaseScene is what the two-queue runner knows about a scene before it is prepared.
type phaseScene struct {
	animated bool
	// dependsOn is the index of the scene whose animation this scene's picture is a frame of, endFrom the index of the scene whose picture the clip ends on;
	// -1 when there is none.
	dependsOn, endFrom int
}

// phaseScenes reads the order constraints of the scenes of a project.
func phaseScenes(cfg *config.Config) []phaseScene {
	at := make(map[string]int, len(cfg.Scenes))
	for i, s := range cfg.Scenes {
		at[s.ID] = i
	}
	find := func(id string) int {
		if i, ok := at[id]; ok && id != "" {
			return i
		}
		return -1
	}
	out := make([]phaseScene, len(cfg.Scenes))
	for i, s := range cfg.Scenes {
		out[i] = phaseScene{animated: isAnimated(cfg, s), dependsOn: find(s.DependsOn), endFrom: find(s.EndFrom)}
	}
	return out
}

// Where a job of one scene stands in the two-queue runner.
const (
	jobPending int8 = iota
	jobRunning
	jobDone
)

// runPhases runs the scenes with the phase plan: every card has a worker; the picture of a scene and its video are two jobs, and a worker takes the next job
// its card can run, in project order, as soon as it is free. A card in animate takes the first video whose picture is ready and, when none is, a picture;
// the other cards only draw. A video waits for its own picture and for the picture its clip ends on (endFrom), a picture that goes on from another scene waits
// for that scene's video (dependsOn). A card runs one job at a time with itself as the only visible device. The first error cancels the rest and is returned
// after every worker has stopped. prepare runs in project order on the CPU, and finish (the clip) runs on the CPU as a scene's last card job ends, so the
// results land by scene index and the output does not depend on the order jobs finish in.
func runPhases[J any](ctx context.Context, scenes []phaseScene, cards []string, animateCards map[string]bool, env []string,
	prepare func(ctx context.Context, i int) (J, error),
	draw func(ctx context.Context, job J, env []string) error,
	animate func(ctx context.Context, job J, env []string) error,
	finish func(ctx context.Context, job J) error) error {
	n := len(scenes)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu        sync.Mutex
		cond      = sync.NewCond(&mu)
		firstErr  error
		jobs      = make([]J, n)
		prepared  = make([]bool, n)
		drawn     = make([]int8, n)
		animated  = make([]int8, n)
		ended     = make([]bool, n) // every card job of the scene is done
		running   int
		preparing = true
		wg        sync.WaitGroup
	)
	fail := func(err error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
		cancel()
		cond.Broadcast()
	}
	go func() { // wakes the workers that wait when the run is cancelled
		<-ctx.Done()
		cond.Broadcast()
	}()

	finishQ := make(chan J, n)
	wg.Add(1)
	go func() { // the clips: CPU work, one at a time, as the scenes end
		defer wg.Done()
		for job := range finishQ {
			if ctx.Err() != nil {
				continue
			}
			if err := finish(ctx, job); err != nil {
				fail(err)
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() {
			mu.Lock()
			preparing = false
			mu.Unlock()
			cond.Broadcast()
		}()
		for i := 0; i < n && ctx.Err() == nil; i++ {
			job, err := prepare(ctx, i)
			if err != nil {
				fail(err)
				return
			}
			mu.Lock()
			jobs[i], prepared[i] = job, true
			mu.Unlock()
			cond.Broadcast()
		}
	}()

	// pending job kinds, with mu held
	drawReady := func(i int) bool {
		s := scenes[i]
		return prepared[i] && drawn[i] == jobPending && (s.dependsOn < 0 || ended[s.dependsOn])
	}
	animateReady := func(i int) bool {
		s := scenes[i]
		return s.animated && prepared[i] && drawn[i] == jobDone && animated[i] == jobPending && (s.endFrom < 0 || drawn[s.endFrom] == jobDone)
	}
	// next picks the job a card can run: ok is false when there is none now. kind is 'd' for a picture and 'a' for a video.
	next := func(canAnimate bool) (idx int, kind byte, ok bool) {
		if canAnimate {
			for i := 0; i < n; i++ {
				if animateReady(i) {
					return i, 'a', true
				}
			}
		}
		for i := 0; i < n; i++ {
			if drawReady(i) {
				return i, 'd', true
			}
		}
		if running == 0 && !preparing {
			// Nothing is ready and nothing runs: take the first pending job whatever it waits for (the stage waits for it by itself), so the run cannot stall.
			for i := 0; i < n; i++ {
				if prepared[i] && drawn[i] == jobPending {
					return i, 'd', true
				}
			}
			if canAnimate {
				for i := 0; i < n; i++ {
					if scenes[i].animated && prepared[i] && drawn[i] == jobDone && animated[i] == jobPending {
						return i, 'a', true
					}
				}
			}
		}
		return 0, 0, false
	}
	// over says there is no job this card will ever take again.
	over := func(canAnimate bool) bool {
		for i := 0; i < n; i++ {
			if drawn[i] == jobPending {
				return false
			}
			if canAnimate && scenes[i].animated && animated[i] == jobPending {
				return false
			}
		}
		return !preparing || n == 0
	}

	var workers sync.WaitGroup
	for _, card := range cards {
		cardEnv := append(append([]string(nil), env...), "CUDA_VISIBLE_DEVICES="+card)
		canAnimate := animateCards[card]
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				mu.Lock()
				var (
					idx  int
					kind byte
					ok   bool
				)
				for {
					if ctx.Err() != nil {
						mu.Unlock()
						return
					}
					if idx, kind, ok = next(canAnimate); ok {
						break
					}
					if over(canAnimate) {
						mu.Unlock()
						return
					}
					cond.Wait()
				}
				job := jobs[idx]
				if kind == 'd' {
					drawn[idx] = jobRunning
				} else {
					animated[idx] = jobRunning
				}
				running++
				mu.Unlock()

				var err error
				if kind == 'd' {
					err = draw(ctx, job, cardEnv)
				} else {
					err = animate(ctx, job, cardEnv)
				}
				inline := kind == 'd' && err == nil && !scenes[idx].animated
				if inline {
					// a scene without a video ends with its picture; animate only closes the scene other scenes may go on from (no card work)
					err = animate(ctx, job, cardEnv)
				}
				if err != nil {
					fail(err)
					return
				}
				mu.Lock()
				running--
				if kind == 'd' {
					drawn[idx] = jobDone
				} else {
					animated[idx] = jobDone
				}
				last := kind == 'a' || inline
				if last {
					ended[idx] = true
				}
				mu.Unlock()
				cond.Broadcast()
				if last {
					finishQ <- job
				}
			}
		}()
	}

	// the finish queue closes when every card worker has stopped; then the finisher ends too
	workers.Wait()
	close(finishQ)
	wg.Wait()
	return firstErr
}
