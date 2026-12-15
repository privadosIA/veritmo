package sched

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never: %s", what)
}

func TestLeaseRunsShareAndAModelIsAlone(t *testing.T) {
	l := NewLease()
	ctx := context.Background()
	r1, _ := l.Shared(ctx, "run a")
	r2, _ := l.Shared(ctx, "run b")
	if s := l.State(); len(s.Shared) != 2 || s.Exclusive != "" {
		t.Fatalf("%+v", s)
	}
	// the model waits for both runs, and says who
	var got atomic.Bool
	done := make(chan func())
	go func() {
		rel, err := l.Exclusive(ctx, "the director")
		if err != nil {
			t.Error(err)
		}
		got.Store(true)
		done <- rel
	}()
	eventually(t, "the model queued", func() bool { return len(l.State().Waiting) == 1 })
	if got.Load() {
		t.Fatal("the model took the GPUs while two runs held them")
	}
	if h := l.State().Holders(); h != "run a, run b" {
		t.Errorf("holders %q", h)
	}
	r1()
	time.Sleep(20 * time.Millisecond)
	if got.Load() {
		t.Fatal("the model took the GPUs while a run held them")
	}
	r2()
	rel := <-done
	if s := l.State(); s.Exclusive != "the director" || len(s.Shared) != 0 {
		t.Errorf("%+v", s)
	}
	// a run that comes while the model has them waits, and goes when it ends: the render is never interrupted, the model is not either
	var ran atomic.Bool
	go func() {
		r, _ := l.Shared(ctx, "run c")
		ran.Store(true)
		r()
	}()
	eventually(t, "the run queued", func() bool { return len(l.State().Waiting) == 1 })
	if ran.Load() {
		t.Fatal("a run started while a model held the GPUs")
	}
	rel()
	rel() // more than once is fine
	eventually(t, "the run went after the model", ran.Load)
}

func TestLeaseIsServedInOrderOfArrival(t *testing.T) {
	l := NewLease()
	ctx := context.Background()
	running, _ := l.Shared(ctx, "run a")
	order := make(chan string, 3)
	go func() { r, _ := l.Exclusive(ctx, "model"); order <- "model"; time.Sleep(20 * time.Millisecond); r() }()
	eventually(t, "the model queued", func() bool { return len(l.State().Waiting) == 1 })
	// a run that arrives after the model does not overtake it, though a run is sharing now
	go func() { r, _ := l.Shared(ctx, "run b"); order <- "run b"; r() }()
	eventually(t, "the second run queued", func() bool { return len(l.State().Waiting) == 2 })
	running()
	if first, second := <-order, <-order; first != "model" || second != "run b" {
		t.Errorf("%s then %s", first, second)
	}
}

func TestLeaseWaitEndsWithTheContextAndLetsTheNextGo(t *testing.T) {
	l := NewLease()
	hold, _ := l.Shared(context.Background(), "run a")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := l.Exclusive(ctx, "model"); err == nil {
		t.Fatal("the model got the GPUs from a run")
	}
	if s := l.State(); len(s.Waiting) != 0 {
		t.Errorf("a gone request still waits: %+v", s)
	}
	// a run behind a model that gave up is no longer held back by it
	hold2, err := l.Shared(context.Background(), "run b")
	if err != nil {
		t.Fatal(err)
	}
	hold()
	hold2()
	if _, ok := l.TryExclusive("model"); !ok {
		t.Error("the GPUs are free and TryExclusive says no")
	}
	if _, ok := l.TryExclusive("another"); ok {
		t.Error("two models at once")
	}
}

func TestHeldContext(t *testing.T) {
	if Held(context.Background()) || !Held(WithHeld(context.Background())) {
		t.Error("Held")
	}
}
