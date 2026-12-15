package pipeline

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/sched"
	"veritmo/internal/project/config"
)

// ltxProject is parallelProject with LTX-2.3 as the engine (the one that takes a last frame) and the scenes in the order of ids.
func ltxProject(t *testing.T, ids ...string) *config.Config {
	t.Helper()
	cfg := parallelProject(t, ids...)
	for _, f := range []string{"ltx.gguf", "ltx_vae.safetensors", "gemma.gguf", "ltx_audio.safetensors", "ltx_conn.safetensors"} {
		if err := os.WriteFile(f, []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg.Defaults.Animate = &config.Animate{Engine: config.EngineLTX, DiffusionModel: "ltx.gguf", VAE: "ltx_vae.safetensors", LLM: "gemma.gguf", AudioVAE: "ltx_audio.safetensors", Connectors: "ltx_conn.safetensors", Frames: 49}
	cfg.Defaults.Resolution = "768x416"
	return cfg
}

// writePNG writes a small picture where the fake diffusion program was told to (the pipeline keeps pictures by their key and needs them to exist).
func writePNG(t *testing.T, args []string) {
	t.Helper()
	for i, a := range args {
		if a == "-o" && i+1 < len(args) {
			f, err := os.Create(args[i+1])
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 8, 8)))
			f.Close()
		}
	}
}

// A clip that ends on the picture of a later scene (end_from) gets it drawn first, once: the later scene finds it and does not draw it again, and the
// engine receives it as the last frame.
func TestEndFrom_TheLaterScenePictureIsDrawnOnceBeforeTheClipAndGivenAsItsLastFrame(t *testing.T) {
	cfg := ltxProject(t, "a", "b", "c")
	cfg.Scenes[0].EndFrom = "b"
	cfg.Scenes[1].EndFrom = "c"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	fr := runner.NewFakeRunner()
	var mu sync.Mutex
	var order []string // "draw:x" and "clip:x" in the order sd was asked
	var fits, clipArgs = map[string]string{}, map[string][]string{}
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		j := strings.Join(inv.Args, " ")
		if inv.Name == "ffmpeg" && strings.Contains(j, "_end.png") {
			for i, a := range inv.Args {
				if a == "-i" {
					mu.Lock()
					fits[inv.Args[len(inv.Args)-1]] = inv.Args[i+1]
					mu.Unlock()
				}
			}
		}
		if res, ok := baseHandler(inv); ok {
			return res
		}
		sc := sceneOfSD(inv.Args)
		mu.Lock()
		defer mu.Unlock()
		if strings.Contains(j, "vid_gen") {
			order = append(order, "clip:"+sc)
			clipArgs[sc] = inv.Args
		} else {
			order = append(order, "draw:"+sc)
			writePNG(t, inv.Args)
		}
		return runner.ScriptedResult{}
	})
	m := &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	if _, err := runParallel(t, cfg, fr, []string{"0"}, sched.NewBudget(100*sched.GiB), m); err != nil {
		t.Fatal(err)
	}
	draws := map[string]int{}
	pos := map[string]int{}
	for i, o := range order {
		pos[o] = i
		if strings.HasPrefix(o, "draw:") {
			draws[o[5:]]++
		}
	}
	for _, id := range []string{"a", "b", "c"} {
		if draws[id] != 1 {
			t.Errorf("the picture of %q was drawn %d times, want once (%v)", id, draws[id], order)
		}
	}
	if pos["draw:b"] > pos["clip:a"] || pos["draw:c"] > pos["clip:b"] {
		t.Errorf("the picture a clip ends on must be drawn before the clip: %v", order)
	}
	if got := fits[filepath.Join(cache.Dir, "scene_a.anim_end.png")]; got != "cache/scene_b.png" {
		t.Errorf("the last picture of clip a is %q, want cache/scene_b.png (fits: %v)", got, fits)
	}
	if !strings.Contains(strings.Join(clipArgs["a"], " "), "--end-img") {
		t.Errorf("the engine was not given the last frame: %v", clipArgs["a"])
	}
	if strings.Contains(strings.Join(clipArgs["c"], " "), "--end-img") {
		t.Errorf("the last clip of the section has no last frame: %v", clipArgs["c"])
	}
}

// The key of a clip that ends on a later picture follows that picture: changing what it is drawn from makes the clip again.
func TestEndFrom_TheClipKeyFollowsThePictureItEndsOn(t *testing.T) {
	cfg := ltxProject(t, "a", "b")
	cfg.Scenes[0].EndFrom = "b"
	k1 := cache.AnimateHash(SceneAnimateParams(cfg, cfg.Scenes[0], ""))
	cfg.Scenes[1].Prompt = "another picture"
	k2 := cache.AnimateHash(SceneAnimateParams(cfg, cfg.Scenes[0], ""))
	cfg.Scenes[1].Prompt = "prompt-b"
	if k1 == k2 {
		t.Error("the clip must be made again when the picture it ends on changes")
	}
	if k3 := cache.AnimateHash(SceneAnimateParams(cfg, cfg.Scenes[0], "")); k3 != k1 {
		t.Error("the key is not stable")
	}
}

func TestEndFrom_IsChecked(t *testing.T) {
	cases := map[string]func(c *config.Config){
		"is not a scene":            func(c *config.Config) { c.Scenes[0].EndFrom = "zz" },
		"must be a scene after":     func(c *config.Config) { c.Scenes[1].EndFrom = "a" },
		"draws its own picture":     func(c *config.Config) { c.Scenes[1].Clip = "x.mp4"; c.Scenes[0].EndFrom = "b" },
		"only works in an animated": func(c *config.Config) { c.Scenes[0].Animate, c.Scenes[0].EndFrom = false, "b" },
		"cannot be combined":        func(c *config.Config) { c.Scenes[0].EndFrom, c.Scenes[0].EndImage = "b", "x.png" },
		"needs minimax-h3": func(c *config.Config) {
			c.Scenes[0].EndFrom = "b"
			c.Defaults.Animate = &config.Animate{DiffusionModel: "w", T5XXL: "t", VAE: "v"}
		},
	}
	for want, mod := range cases {
		cfg := ltxProject(t, "a", "b")
		mod(cfg)
		err := cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: not refused, error = %v", want, err)
		}
	}
}

// refreshProject is ltxProject with an editing model and the reference of the cast in the sources, and b going on from a with a refresh.
func refreshProject(t *testing.T) *config.Config {
	t.Helper()
	cfg := ltxProject(t, "a", "b")
	for _, f := range []string{"k.gguf", "ae.safetensors", "c.safetensors", "t.safetensors"} {
		if err := os.WriteFile(f, []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(config.SourcesSubdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config.SourcesSubdir, "evan.png"), []byte("reference"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg.Defaults.Retouch = &config.Retouch{ModelSet: config.ModelSet{DiffusionModel: "k.gguf", VAE: "ae.safetensors", ClipL: "c.safetensors", T5XXL: "t.safetensors"}}
	cfg.Scenes[0].Retouch = "evan.png"
	cfg.Scenes[1].DependsOn, cfg.Scenes[1].Refresh = "a", "evan.png"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	return cfg
}

// A chained clip with `refresh` has its first frame (the one it goes on from) redrawn lightly by the editing model, from the frame with the reference as the
// identity, after the clip before is made and before it is animated; and the refreshed picture is what the clip is animated from.
func TestRefresh_TheFrameOfAChainedClipPassesThroughTheEditingModelBeforeItIsAnimated(t *testing.T) {
	cfg := refreshProject(t)
	fr := runner.NewFakeRunner()
	var mu sync.Mutex
	var order []string
	var refreshArgs []string
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if res, ok := baseHandler(inv); ok {
			return res
		}
		j := strings.Join(inv.Args, " ")
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.Contains(j, "vid_gen"):
			order = append(order, "clip:"+sceneOfSD(inv.Args))
		case strings.Contains(j, "scene_b.refreshed.png"):
			order = append(order, "refresh:b")
			refreshArgs = inv.Args
			writePNG(t, inv.Args)
		default:
			order = append(order, "draw:"+sceneOfSD(inv.Args))
			writePNG(t, inv.Args)
		}
		return runner.ScriptedResult{}
	})
	m := &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	if _, err := runParallel(t, cfg, fr, []string{"0"}, sched.NewBudget(100*sched.GiB), m); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, " "); got != "draw:a clip:a refresh:b clip:b" {
		t.Fatalf("order = %q, want the first picture, its clip, the refresh of the next frame, its clip", got)
	}
	j := strings.Join(refreshArgs, " ")
	for _, want := range []string{"-i cache/scene_b.refresh.png", "-r cache/scene_b.init.png", "--strength 0.3", "-W 768 -H 416", "k.gguf"} {
		if !strings.Contains(j, want) {
			t.Errorf("%q missing from the refresh call: %s", want, j)
		}
	}
	if _, err := os.Stat(filepath.Join("cache", "scene_b.refreshed.png")); err == nil {
		t.Error("the refreshed picture must replace the frame, not stay beside it")
	}
}

// The key of the first frame of a refreshed clip follows the reference, the strength and the prompt: change any and it is made again.
func TestRefresh_TheKeyOfTheFrameFollowsTheReferenceAndTheStrength(t *testing.T) {
	cfg := refreshProject(t)
	k1, err := VideoImageHash(cfg, cfg.Scenes[1], "")
	if err != nil {
		t.Fatal(err)
	}
	plain := cfg.Scenes[1]
	plain.Refresh = ""
	if kp, _ := VideoImageHash(cfg, plain, ""); kp == k1 {
		t.Error("a refreshed frame is not the same picture as the plain one")
	}
	v := 0.4
	cfg.Defaults.Retouch.RefreshStrength = &v
	if k2, _ := VideoImageHash(cfg, cfg.Scenes[1], ""); k2 == k1 {
		t.Error("changing the strength must make the frame again")
	}
	cfg.Defaults.Retouch.RefreshStrength = nil
	if err := os.WriteFile(filepath.Join(config.SourcesSubdir, "evan.png"), []byte("another face"), 0o644); err != nil {
		t.Fatal(err)
	}
	if k3, _ := VideoImageHash(cfg, cfg.Scenes[1], ""); k3 == k1 {
		t.Error("changing the reference must make the frame again")
	}
}
