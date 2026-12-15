package sched

// lease.go: the GPUs are shared by two kinds of work that must not hold them at once: the runs of Veritmo (sd and the other models, each many at a time on
// their own lanes) and a local language model on the GPUs (the director of a videoclip, which wants a whole song's batches on them and unloads at the end).
// The Lease is the turn between them: any number of runs share it, a model holds it alone, and whoever asks first goes first, so a stream of runs does not
// keep the model waiting for ever and a model does not jump a render that was queued before it. A render that is running is never interrupted. See openspec
// share-gpu-with-local-llm, D2.

import (
	"context"
	"strings"
	"sync"
)

// Lease is a shared/exclusive turn over the GPUs, served in order of arrival.
type Lease struct {
	mu     sync.Mutex
	shared map[*hold]bool
	excl   *hold
	queue  []*hold
}

type hold struct {
	label     string
	exclusive bool
	ready     chan struct{}
}

// GPU is the lease of this process's GPUs.
var GPU = NewLease()

// NewLease returns a free lease.
func NewLease() *Lease { return &Lease{shared: map[*hold]bool{}} }

// Shared takes a share of the GPUs for work that runs beside other work (a run), waiting while a model holds them or someone asked for them before.
// label says who holds it, for whoever has to wait. The release function is safe to call more than once.
func (l *Lease) Shared(ctx context.Context, label string) (func(), error) {
	return l.acquire(ctx, &hold{label: label, ready: make(chan struct{})})
}

// Exclusive takes the GPUs alone, for a model, waiting until every holder and every earlier request is done.
func (l *Lease) Exclusive(ctx context.Context, label string) (func(), error) {
	return l.acquire(ctx, &hold{label: label, exclusive: true, ready: make(chan struct{})})
}

// TryExclusive takes the GPUs alone only if that is possible right now.
func (l *Lease) TryExclusive(label string) (func(), bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := &hold{label: label, exclusive: true, ready: make(chan struct{})}
	if len(l.queue) == 0 && l.excl == nil && len(l.shared) == 0 {
		l.excl = h
		return l.releaser(h), true
	}
	return nil, false
}

func (l *Lease) acquire(ctx context.Context, h *hold) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l.mu.Lock()
	l.queue = append(l.queue, h)
	l.grantLocked()
	l.mu.Unlock()
	select {
	case <-h.ready:
		return l.releaser(h), nil
	case <-ctx.Done():
		l.mu.Lock()
		select {
		case <-h.ready: // granted as the context ended: give it back
			l.mu.Unlock()
			l.releaser(h)()
		default:
			for i, x := range l.queue {
				if x == h {
					l.queue = append(l.queue[:i], l.queue[i+1:]...)
					break
				}
			}
			l.grantLocked() // the one behind it may now go
			l.mu.Unlock()
		}
		return nil, ctx.Err()
	}
}

func (l *Lease) releaser(h *hold) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			if h.exclusive {
				l.excl = nil
			} else {
				delete(l.shared, h)
			}
			l.grantLocked()
			l.mu.Unlock()
		})
	}
}

// grantLocked serves the head of the queue while it can go: a share when no model holds the GPUs, a model when nothing holds them.
func (l *Lease) grantLocked() {
	for len(l.queue) > 0 {
		h := l.queue[0]
		if h.exclusive {
			if l.excl != nil || len(l.shared) > 0 {
				return
			}
			l.excl = h
		} else {
			if l.excl != nil {
				return
			}
			l.shared[h] = true
		}
		l.queue = l.queue[1:]
		close(h.ready)
	}
}

// State is who holds the lease and who waits for it.
type State struct {
	Exclusive string   `json:"exclusive,omitempty"`
	Shared    []string `json:"shared,omitempty"`
	Waiting   []string `json:"waiting,omitempty"`
}

// State reads who holds and who waits.
func (l *Lease) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	var s State
	if l.excl != nil {
		s.Exclusive = l.excl.label
	}
	for h := range l.shared {
		s.Shared = append(s.Shared, h.label)
	}
	for _, h := range l.queue {
		s.Waiting = append(s.Waiting, h.label)
	}
	sortStrings(s.Shared)
	return s
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// Holders is who has the GPUs now, in one sentence for a message: "run chicas-patines", "the director of El faro".
func (s State) Holders() string {
	if s.Exclusive != "" {
		return s.Exclusive
	}
	return strings.Join(s.Shared, ", ")
}

type heldKey struct{}

// WithHeld marks a context whose caller already holds the lease, so the work done in it (a director's batches) does not ask for it again.
func WithHeld(ctx context.Context) context.Context { return context.WithValue(ctx, heldKey{}, true) }

// Held says whether the caller of ctx already holds the lease.
func Held(ctx context.Context) bool { v, _ := ctx.Value(heldKey{}).(bool); return v }
