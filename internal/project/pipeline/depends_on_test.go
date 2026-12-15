package pipeline

import (
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/sched"
)

// A scene that goes on from another (depends_on) draws no picture of its own: it takes the frame of the first one's animation that follows the last it
// shows, and not before that animation is ready, even with two cards that would otherwise start both at once.
func TestDependsOn_TheSecondClipWaitsForTheFirstAndStartsFromItsFrame(t *testing.T) {
	cfg := parallelProject(t, "a", "b")
	cfg.Scenes[1].DependsOn = "a"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	fr := runner.NewFakeRunner()
	var mu sync.Mutex
	var aAnimated, bExtracted time.Time
	var extractArgs []string
	renders := map[string]int{}
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name == "ffmpeg" {
			j := strings.Join(inv.Args, " ")
			if strings.Contains(j, "select=eq(n") && strings.Contains(j, "scene_a.anim.mp4") {
				mu.Lock()
				bExtracted, extractArgs = time.Now(), inv.Args
				mu.Unlock()
			}
		}
		if res, ok := baseHandler(inv); ok {
			return res
		}
		sc := sceneOfSD(inv.Args)
		if strings.Contains(strings.Join(inv.Args, " "), "vid_gen") {
			if sc == "a" {
				time.Sleep(150 * time.Millisecond) // the first clip takes its time: the second must not start meanwhile
				mu.Lock()
				aAnimated = time.Now()
				mu.Unlock()
			}
		} else {
			mu.Lock()
			renders[sc]++
			mu.Unlock()
		}
		return runner.ScriptedResult{}
	})
	m := &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	if _, err := runParallel(t, cfg, fr, []string{"0", "1"}, sched.NewBudget(100*sched.GiB), m); err != nil {
		t.Fatal(err)
	}
	if extractArgs == nil {
		t.Fatal("the frame of the first animation was never taken")
	}
	if bExtracted.Before(aAnimated) {
		t.Errorf("the second scene took its picture %v before the first animation was ready", aAnimated.Sub(bExtracted))
	}
	want := "select=eq(n\\," + strconv.Itoa(cfg.ContinuationFrame(cfg.Scenes[0])) + ")"
	if !strings.Contains(strings.Join(extractArgs, " "), want) || extractArgs[len(extractArgs)-1] != "cache/scene_b.png" {
		t.Errorf("frame extraction = %v, want %s into cache/scene_b.png", extractArgs, want)
	}
	if renders["a"] != 1 || renders["b"] != 0 {
		t.Errorf("pictures drawn by the diffusion program: %v, want the first scene's only", renders)
	}
}

// The picture of the second clip is made from the first one's animation: changing what the first was animated from makes the second again.
func TestDependsOn_ImageHashFollowsTheFirstClip(t *testing.T) {
	cfg := parallelProject(t, "a", "b")
	cfg.Scenes[1].DependsOn = "a"
	h1, err := VideoImageHash(cfg, cfg.Scenes[1], "")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Scenes[0].MotionPrompt = "something else"
	h2, _ := VideoImageHash(cfg, cfg.Scenes[1], "")
	cfg.Scenes[0].MotionPrompt = "motion-a"
	cfg.Scenes[0].Prompt = "another picture"
	h3, _ := VideoImageHash(cfg, cfg.Scenes[1], "")
	if h1 == h2 || h1 == h3 || h2 == h3 {
		t.Errorf("hashes %s %s %s: a change in the first clip's animation or picture must change the second's", h1, h2, h3)
	}
	cfg.Scenes[0].Prompt = "prompt-a"
	if h4, _ := VideoImageHash(cfg, cfg.Scenes[1], ""); h4 != h1 {
		t.Errorf("the hash is not stable: %s != %s", h4, h1)
	}
}
