package pipeline

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/sched"
	"veritmo/internal/project/config"
)

// The phase plan on the real stages of a video run with a fake sd: which card each job lands on, and that the result is the one of the scene mode.

func phaseProject(t *testing.T) *config.Config {
	t.Helper()
	cfg := animateProject(t)
	seed := 9
	cfg.Scenes = []config.Scene{
		{ID: "one", Prompt: "a city", TTSText: "One.", Speed: 1, Seed: &seed, Animate: true, MotionPrompt: "cars"},
		{ID: "two", Prompt: "a park", TTSText: "Two.", Speed: 1, Seed: &seed, Animate: true, MotionPrompt: "birds"},
		{ID: "three", Prompt: "a sea", TTSText: "Three.", Speed: 1, Seed: &seed},
		{ID: "four", Prompt: "a hill", TTSText: "Four.", Speed: 1, Seed: &seed, Animate: true, MotionPrompt: "wind"},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func isVideoJob(inv runner.Invocation) bool {
	return inv.Name == "sd" && strings.Contains(strings.Join(inv.Args, " "), "vid_gen")
}

func runPhaseProject(t *testing.T, cfg *config.Config, fr *runner.FakeRunner, gpus, animate []string) (*cache.Manifest, string) {
	t.Helper()
	m := &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	var buf bytes.Buffer
	if _, err := runVideoOverlap(context.Background(), cfg, events.New(&buf, true), fr, ttsRunnerAdapter{r: fr}, assembleRunnerAdapter{r: fr},
		m, cache.NewOnlyFilter(""), false, nil, "tmp", "", gpus, animate, nil, 0, nil); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}
	return m, strings.ReplaceAll(concatOf(t), mustGetwd(t), "")
}

func TestPhasePlan_EachKindOfJobLandsOnItsCard(t *testing.T) {
	cfg := phaseProject(t)
	var mu sync.Mutex
	var cardOfVideo, cardOfPicture = map[string]bool{}, map[string]bool{}
	var busy = map[string]*atomic.Int32{"0": {}, "1": {}}
	var twoAtOnce atomic.Bool
	fr := sayRunner(func(inv runner.Invocation) error {
		if inv.Name != "sd" {
			return nil
		}
		card := cardOf(inv.Env)
		if busy[card].Add(1) > 1 {
			twoAtOnce.Store(true)
		}
		mu.Lock()
		if isVideoJob(inv) {
			cardOfVideo[card] = true
		} else {
			cardOfPicture[card] = true
		}
		mu.Unlock()
		time.Sleep(15 * time.Millisecond)
		busy[card].Add(-1)
		return nil
	})
	runPhaseProject(t, cfg, fr, []string{"1", "0"}, []string{"1"})
	if len(cardOfVideo) != 1 || !cardOfVideo["1"] {
		t.Errorf("the videos ran on cards %v, want only card 1", cardOfVideo)
	}
	if !cardOfPicture["0"] {
		t.Errorf("the small card drew no picture: pictures on %v", cardOfPicture)
	}
	if twoAtOnce.Load() {
		t.Error("a card ran two sd processes at once")
	}
}

func TestPhasePlan_TheResultIsTheOneOfTheSceneMode(t *testing.T) {
	var lists, manifests [2]string
	for i, plan := range []struct{ gpus, animate []string }{{[]string{"0", "1"}, nil}, {[]string{"1", "0"}, []string{"1"}}} {
		cfg := phaseProject(t)
		m, list := runPhaseProject(t, cfg, sayRunner(nil), plan.gpus, plan.animate)
		lists[i] = list
		var order []string
		for _, s := range cfg.Scenes {
			e := m.Scenes[s.ID]
			order = append(order, fmt.Sprintf("%s|%s|%s|%s|%s", s.ID, e.AudioHash, e.ImageHash, e.ClipHash, e.AnimateHash))
		}
		manifests[i] = strings.Join(order, "\n")
	}
	if lists[0] != lists[1] {
		t.Errorf("the order of the clips changed:\n%s\nvs\n%s", lists[0], lists[1])
	}
	if manifests[0] != manifests[1] {
		t.Errorf("the hashes changed:\n%s\nvs\n%s", manifests[0], manifests[1])
	}
}

func TestPhasePlan_OneCardIsTheSequentialRun(t *testing.T) {
	cfg := phaseProject(t)
	fr := sayRunner(nil)
	runPhaseProject(t, cfg, fr, []string{"1"}, nil)
	// with the plan off the order of the invocations is the sequential one: every sd of a scene before the next scene's
	last := -1
	for i, c := range fr.Calls() {
		if c.Name == "sd" && strings.Contains(strings.Join(c.Args, " "), "scene_two") {
			if last < 0 {
				last = i
			}
		}
		if c.Name == "sd" && strings.Contains(strings.Join(c.Args, " "), "scene_one") && last >= 0 {
			t.Fatalf("scene one's sd (call %d) comes after scene two's (call %d)", i, last)
		}
	}
}

// Two jobs of different kinds on two cards share the RAM budget: when it does not hold both, one waits; and a job larger than the whole budget runs alone.
func TestPhasePlan_TheJobsOfBothCardsShareTheRAMBudget(t *testing.T) {
	cfg := phaseProject(t)
	var busy, peak atomic.Int32
	fr := sayRunner(func(inv runner.Invocation) error {
		if inv.Name != "sd" {
			return nil
		}
		n := busy.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		busy.Add(-1)
		return nil
	})
	m := &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	var buf bytes.Buffer
	done := make(chan error, 1)
	go func() {
		_, err := runVideoOverlap(context.Background(), cfg, events.New(&buf, true), fr, ttsRunnerAdapter{r: fr}, assembleRunnerAdapter{r: fr},
			m, cache.NewOnlyFilter(""), false, nil, "tmp", "", []string{"1", "0"}, []string{"1"}, sched.NewBudget(1), 0, nil)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the run stalled on the RAM budget")
	}
	if peak.Load() != 1 {
		t.Errorf("%d sd processes at once with a budget that holds none of them together, want 1", peak.Load())
	}
}
