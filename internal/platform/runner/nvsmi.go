package runner

// nvsmi.go: nvidia-smi is asked many times per request (the environment report alone asks it five or six times, plus once per program), and with the
// driver's persistence mode off every call starts the driver again: seconds on a machine where nobody has used the card for a while. What does not change
// while the program runs (name, total memory, driver, uuid, version) is asked once and kept; what does (free and used memory, utilization, the programs
// that hold memory) is kept for a moment, so a request that needs it three times asks once, and several at once share the answer.

import (
	"context"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"

	"veritmo/internal/platform/legacyname"
)

const (
	// smiStaticTTL is how long what does not change is kept: a driver upgrade needs the server restarted to be used anyway.
	smiStaticTTL = 10 * time.Minute
	// smiLiveTTL is how long what changes is kept: the same request, and the ones that arrive with it.
	smiLiveTTL = 1500 * time.Millisecond
)

// logSMI writes every real call and what it took in the log of the server (VERITMO_LOG_SMI=1): to see what a slow reading is waiting for.
var logSMI = legacyname.Getenv("LOG_SMI") == "1"

// smiLiveFields are the parts of a query that change while the program runs.
var smiLiveFields = []string{"memory.free", "memory.used", "utilization", "temperature", "power", "compute-apps", "clocks", "fan", "pstate"}

// smiTTL is how long the answer to these arguments is kept.
func smiTTL(args []string) time.Duration {
	joined := strings.Join(args, " ")
	for _, f := range smiLiveFields {
		if strings.Contains(joined, f) {
			return smiLiveTTL
		}
	}
	return smiStaticTTL
}

// SMIStats is what the cache did since the program started (or since ResetNvidiaSMI): Calls are the times nvidia-smi was really started, Hits the answers
// that came from the memory, Spent the time those calls took.
type SMIStats struct {
	Calls, Hits int
	Spent       time.Duration
}

type smiEntry struct {
	at   time.Time
	out  []byte
	err  error
	done chan struct{} // closed when the call that makes it ends
}

type smiCacheT struct {
	mu      sync.Mutex
	entries map[string]*smiEntry
	stats   SMIStats
	now     func() time.Time
}

var smiCache = &smiCacheT{entries: map[string]*smiEntry{}, now: time.Now}

// do answers from memory when the answer is young enough, joins the call that is already making it, or makes it. A failed answer is not kept.
func (c *smiCacheT) do(args []string, fn func() ([]byte, error)) ([]byte, error) {
	key := strings.Join(args, "\x00")
	ttl := smiTTL(args)
	for {
		c.mu.Lock()
		e := c.entries[key]
		if e != nil {
			select {
			case <-e.done: // finished
				if e.err == nil && c.now().Sub(e.at) < ttl {
					c.stats.Hits++
					out := append([]byte(nil), e.out...)
					c.mu.Unlock()
					return out, nil
				}
				delete(c.entries, key)
				e = nil
			default: // somebody is asking it right now: wait for that answer
				c.mu.Unlock()
				<-e.done
				c.mu.Lock()
				if e.err == nil {
					c.stats.Hits++
					out := append([]byte(nil), e.out...)
					c.mu.Unlock()
					return out, nil
				}
				c.mu.Unlock()
				continue // it failed (maybe for the other one's context): ask it ourselves
			}
		}
		e = &smiEntry{done: make(chan struct{})}
		c.entries[key] = e
		c.mu.Unlock()

		start := c.now()
		out, err := fn()
		c.mu.Lock()
		e.out, e.err, e.at = out, err, c.now()
		c.stats.Calls++
		c.stats.Spent += c.now().Sub(start)
		if logSMI {
			log.Printf("nvidia-smi %s: %s (error: %v)", strings.Join(args, " "), c.now().Sub(start).Round(time.Millisecond), err)
		}
		if err != nil {
			delete(c.entries, key)
		}
		c.mu.Unlock()
		close(e.done)
		if err != nil {
			return nil, err
		}
		return append([]byte(nil), out...), nil
	}
}

// NvidiaSMI runs nvidia-smi with args for the places that start it without a runner; it shares the memory of the runner's.
func NvidiaSMI(ctx context.Context, args ...string) ([]byte, error) {
	return smiCache.do(args, func() ([]byte, error) { return exec.CommandContext(ctx, "nvidia-smi", args...).Output() })
}

// NvidiaSMIStats says what the memory of nvidia-smi has done so far.
func NvidiaSMIStats() SMIStats {
	smiCache.mu.Lock()
	defer smiCache.mu.Unlock()
	return smiCache.stats
}

// ResetNvidiaSMI forgets every answer and the counts (the tests that change what a fake nvidia-smi says between two calls).
func ResetNvidiaSMI() {
	smiCache.mu.Lock()
	defer smiCache.mu.Unlock()
	smiCache.entries = map[string]*smiEntry{}
	smiCache.stats = SMIStats{}
}
