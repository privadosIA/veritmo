package pipeline

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// phaseRecorder stands for the stages of a run: it never touches a card, it records who ran what, when, and on which one.
type phaseRecorder struct {
	mu        sync.Mutex
	inflight  map[string]int
	maxFlight map[string]int
	log       []string
	drawnAt   map[int]time.Time
	animAt    map[int]time.Time
	endedAt   map[int]time.Time
	finished  []int
	cardOf    map[string]string
}

func newPhaseRecorder() *phaseRecorder {
	return &phaseRecorder{inflight: map[string]int{}, maxFlight: map[string]int{}, drawnAt: map[int]time.Time{}, animAt: map[int]time.Time{}, endedAt: map[int]time.Time{}, cardOf: map[string]string{}}
}

func cardOf(env []string) string {
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, "CUDA_VISIBLE_DEVICES="); ok {
			return v
		}
	}
	return ""
}

func (r *phaseRecorder) run(kind string, idx int, env []string, d time.Duration, fail map[string]error) error {
	card := cardOf(env)
	r.mu.Lock()
	r.inflight[card]++
	if r.inflight[card] > r.maxFlight[card] {
		r.maxFlight[card] = r.inflight[card]
	}
	r.log = append(r.log, kind+string(rune('0'+idx))+"@"+card)
	r.cardOf[kind+string(rune('0'+idx))] = card
	r.mu.Unlock()
	time.Sleep(d)
	r.mu.Lock()
	r.inflight[card]--
	now := time.Now()
	switch kind {
	case "d":
		r.drawnAt[idx] = now
	case "a":
		r.animAt[idx] = now
	}
	r.mu.Unlock()
	return fail[kind+string(rune('0'+idx))]
}

func (r *phaseRecorder) phases(scenes []phaseScene, drawD, animD time.Duration, cards []string, anim map[string]bool, fail map[string]error) error {
	return runPhases(context.Background(), scenes, cards, anim, []string{"X=1"},
		func(ctx context.Context, i int) (int, error) { return i, nil },
		func(ctx context.Context, job int, env []string) error { return r.run("d", job, env, drawD, fail) },
		func(ctx context.Context, job int, env []string) error {
			if scenes[job].animated {
				err := r.run("a", job, env, animD, fail)
				r.mu.Lock()
				r.endedAt[job] = time.Now()
				r.mu.Unlock()
				return err
			}
			r.mu.Lock()
			r.endedAt[job] = time.Now()
			r.mu.Unlock()
			return nil
		},
		func(ctx context.Context, job int) error {
			r.mu.Lock()
			r.finished = append(r.finished, job)
			r.mu.Unlock()
			return nil
		})
}

func TestRunPhasesTheSmallCardDrawsAndTheBigOneAnimates(t *testing.T) {
	scenes := []phaseScene{{animated: true, dependsOn: -1, endFrom: -1}, {animated: true, dependsOn: -1, endFrom: -1}, {animated: true, dependsOn: -1, endFrom: -1}, {animated: true, dependsOn: -1, endFrom: -1}}
	r := newPhaseRecorder()
	if err := r.phases(scenes, 5*time.Millisecond, 40*time.Millisecond, []string{"1", "0"}, map[string]bool{"1": true}, nil); err != nil {
		t.Fatal(err)
	}
	for i := range scenes {
		if r.cardOf["a"+string(rune('0'+i))] != "1" {
			t.Errorf("the video of scene %d ran on card %q, want 1 (log %v)", i, r.cardOf["a"+string(rune('0'+i))], r.log)
		}
	}
	for card, m := range r.maxFlight {
		if m > 1 {
			t.Errorf("card %s ran %d jobs at once", card, m)
		}
	}
	if len(r.finished) != len(scenes) {
		t.Errorf("finished %v, want every scene once", r.finished)
	}
	drewOnSmall := 0
	for k, c := range r.cardOf {
		if strings.HasPrefix(k, "d") && c == "0" {
			drewOnSmall++
		}
	}
	if drewOnSmall == 0 {
		t.Errorf("the small card drew nothing: %v", r.log)
	}
	for i := range scenes {
		if r.animAt[i].Before(r.drawnAt[i]) {
			t.Errorf("the video of scene %d ended before its picture was drawn", i)
		}
	}
}

func TestRunPhasesTheBigCardDrawsWhenNoVideoIsReady(t *testing.T) {
	scenes := []phaseScene{{animated: true, dependsOn: -1, endFrom: -1}, {animated: true, dependsOn: -1, endFrom: -1}, {animated: true, dependsOn: -1, endFrom: -1}}
	r := newPhaseRecorder()
	// one card that animates and nothing else: it must draw too
	if err := r.phases(scenes, time.Millisecond, time.Millisecond, []string{"1"}, map[string]bool{"1": true}, nil); err != nil {
		t.Fatal(err)
	}
	if len(r.finished) != 3 {
		t.Fatalf("finished %v", r.finished)
	}
	for k, c := range r.cardOf {
		if c != "1" {
			t.Errorf("%s ran on card %s", k, c)
		}
	}
}

func TestRunPhasesKeepsTheOrderConstraints(t *testing.T) {
	// scene 1 goes on from the animation of scene 0; the clip of scene 2 ends on the picture of scene 3
	scenes := []phaseScene{
		{animated: true, dependsOn: -1, endFrom: -1},
		{animated: true, dependsOn: 0, endFrom: -1},
		{animated: true, dependsOn: -1, endFrom: 3},
		{animated: false, dependsOn: -1, endFrom: -1},
	}
	r := newPhaseRecorder()
	if err := r.phases(scenes, 5*time.Millisecond, 20*time.Millisecond, []string{"1", "0"}, map[string]bool{"1": true}, nil); err != nil {
		t.Fatal(err)
	}
	if !r.drawnAt[1].After(r.endedAt[0]) {
		t.Errorf("the picture of scene 1 was drawn before the video of scene 0 ended")
	}
	if r.animAt[2].Before(r.drawnAt[3]) {
		t.Errorf("the clip of scene 2 was made before the picture it ends on")
	}
	if len(r.finished) != 4 {
		t.Errorf("finished %v, want 4", r.finished)
	}
}

func TestRunPhasesAFailureStopsTheRunAndReturnsIt(t *testing.T) {
	boom := errors.New("boom")
	scenes := make([]phaseScene, 6)
	for i := range scenes {
		scenes[i] = phaseScene{animated: true, dependsOn: -1, endFrom: -1}
	}
	r := newPhaseRecorder()
	done := make(chan error, 1)
	go func() {
		done <- r.phases(scenes, 5*time.Millisecond, 20*time.Millisecond, []string{"1", "0"}, map[string]bool{"1": true}, map[string]error{"d1": boom})
	}()
	select {
	case err := <-done:
		if !errors.Is(err, boom) {
			t.Fatalf("error = %v, want boom", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the run did not stop")
	}
	if len(r.finished) == len(scenes) {
		t.Error("every scene finished although one failed")
	}
}

func TestRunPhasesNeverStallsOnAConstraintThatCannotBeMet(t *testing.T) {
	// the picture of scene 0 asks for the video of scene 1 and the other way round: nothing is ready, the runner takes a job anyway
	scenes := []phaseScene{{animated: false, dependsOn: -1, endFrom: -1}, {animated: false, dependsOn: -1, endFrom: -1}}
	scenes[0].dependsOn, scenes[1].dependsOn = 1, 0
	r := newPhaseRecorder()
	done := make(chan error, 1)
	go func() {
		done <- r.phases(scenes, time.Millisecond, time.Millisecond, []string{"1", "0"}, map[string]bool{"1": true}, nil)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the run stalled")
	}
}

func TestRunPhasesWithNoScenesReturns(t *testing.T) {
	r := newPhaseRecorder()
	if err := r.phases(nil, 0, 0, []string{"0", "1"}, map[string]bool{"1": true}, nil); err != nil {
		t.Fatal(err)
	}
}
