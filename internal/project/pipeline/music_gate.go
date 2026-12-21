package pipeline

import (
	"context"
	"sync"

	"veritmo/internal/platform/cache"
	"veritmo/internal/project/config"
)

// songGate orders the tracks of one music run by what they read (change add-song-parts, design D4). A track whose source is a song of this run, or a mix of
// tracks of it, that comes earlier in the project waits for that track's item to end; items are taken in project order, so the earlier one is always already
// taken and the wait cannot be a cycle. A track that reads one that is later in the project does not wait (it reads the file it already has, as before), and a
// track that is not in the run is not waited for.
type songGate struct {
	mu      sync.Mutex
	order   map[string]int
	done    map[string]chan struct{}
	ok      map[string]bool
	started map[string]bool
}

func newSongGate(cfg *config.Config, only cache.OnlyFilter) *songGate {
	g := &songGate{order: map[string]int{}, done: map[string]chan struct{}{}, ok: map[string]bool{}, started: map[string]bool{}}
	for i, t := range cfg.Tracks {
		if only.ShouldProcess(t.ID) {
			g.order[t.ID] = i
			g.done[t.ID] = make(chan struct{})
		}
	}
	return g
}

func (g *songGate) begin(id string) {
	g.mu.Lock()
	g.started[id] = true
	g.mu.Unlock()
}

// finish records how the item of the track ended and wakes the tracks that wait for it.
func (g *songGate) finish(id string, ok bool) {
	g.mu.Lock()
	g.ok[id] = ok
	ch := g.done[id]
	g.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

// deps are the tracks of this run, earlier than the track at idx, that its source needs.
func (g *songGate) deps(cfg *config.Config, t config.Track, idx int) []string {
	var out []string
	for _, id := range cfg.SourceTracks(t) {
		if i, in := g.order[id]; in && i < idx && id != t.ID {
			out = append(out, id)
		}
	}
	return out
}

// wait blocks until the tracks the track at idx reads, made in this run, have ended. It answers the id of the first that did not end well (or was stopped), "" when
// all of them did.
func (g *songGate) wait(ctx context.Context, cfg *config.Config, t config.Track, idx int) string {
	for _, id := range g.deps(cfg, t, idx) {
		select {
		case <-g.done[id]:
		case <-ctx.Done():
			return id
		}
		g.mu.Lock()
		ok := g.ok[id]
		g.mu.Unlock()
		if !ok {
			return id
		}
	}
	return ""
}

// unreached lists, for the tracks that never started because the run stopped, the song each one needed that did not end well: the pairs {track, song}.
func (g *songGate) unreached(cfg *config.Config) [][2]string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out [][2]string
	for idx, t := range cfg.Tracks {
		if _, in := g.order[t.ID]; !in || g.started[t.ID] {
			continue
		}
		for _, id := range cfg.SourceTracks(t) {
			if i, in := g.order[id]; in && i < idx && id != t.ID {
				if done, finished := g.ok[id]; finished && !done {
					out = append(out, [2]string{t.ID, id})
					break
				}
			}
		}
	}
	return out
}
