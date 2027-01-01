package runner

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWhatDoesNotChangeIsKeptLongAndWhatChangesShort(t *testing.T) {
	for _, a := range [][]string{{"--version"}, {"--query-gpu=index,name,memory.total", "--format=csv"}, {"--query-gpu=index,uuid"}, {"--query-gpu=name,driver_version,compute_cap"}} {
		if smiTTL(a) != smiStaticTTL {
			t.Errorf("%v should be kept long", a)
		}
	}
	for _, a := range [][]string{{"--query-gpu=index,memory.free"}, {"--query-gpu=memory.used"}, {"--query-compute-apps=pid,used_memory"}, {"--query-gpu=utilization.gpu"}} {
		if smiTTL(a) != smiLiveTTL {
			t.Errorf("%v should be kept short", a)
		}
	}
}

func fakeSMI(now *time.Time) (*smiCacheT, *atomic.Int32) {
	return &smiCacheT{entries: map[string]*smiEntry{}, now: func() time.Time { return *now }}, &atomic.Int32{}
}

func TestTheSecondAskComesFromMemoryUntilItIsOld(t *testing.T) {
	now := time.Unix(1000, 0)
	c, calls := fakeSMI(&now)
	ask := func(args ...string) string {
		out, err := c.do(args, func() ([]byte, error) { calls.Add(1); return []byte("answer"), nil })
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	ask("--query-gpu=name")
	ask("--query-gpu=name")
	if calls.Load() != 1 {
		t.Fatalf("the name was asked %d times", calls.Load())
	}
	ask("--query-gpu=memory.free")
	now = now.Add(time.Second)
	ask("--query-gpu=memory.free")
	if calls.Load() != 2 {
		t.Fatalf("the free memory a second later was asked again: %d calls", calls.Load())
	}
	now = now.Add(time.Second)
	ask("--query-gpu=memory.free")
	if calls.Load() != 3 {
		t.Errorf("the free memory two seconds later was not asked again: %d calls", calls.Load())
	}
	now = now.Add(11 * time.Minute)
	ask("--query-gpu=name")
	if calls.Load() != 4 {
		t.Errorf("the name after eleven minutes was not asked again: %d calls", calls.Load())
	}
	if c.stats.Calls != 4 || c.stats.Hits != 2 {
		t.Errorf("the counts: %+v", c.stats)
	}
}

func TestSeveralAtOnceShareOneCall(t *testing.T) {
	now := time.Unix(1000, 0)
	c, calls := fakeSMI(&now)
	release := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := c.do([]string{"--query-gpu=memory.free"}, func() ([]byte, error) { calls.Add(1); <-release; return []byte("1"), nil })
			if err != nil || string(out) != "1" {
				t.Errorf("%q %v", out, err)
			}
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Errorf("eight at once made %d calls", calls.Load())
	}
}

func TestAFailureIsNotKept(t *testing.T) {
	now := time.Unix(1000, 0)
	c, calls := fakeSMI(&now)
	if _, err := c.do([]string{"--version"}, func() ([]byte, error) { calls.Add(1); return nil, errors.New("no driver") }); err == nil {
		t.Fatal("the failure was swallowed")
	}
	out, err := c.do([]string{"--version"}, func() ([]byte, error) { calls.Add(1); return []byte("ok"), nil })
	if err != nil || string(out) != "ok" || calls.Load() != 2 {
		t.Errorf("%q %v after %d calls", out, err, calls.Load())
	}
}
