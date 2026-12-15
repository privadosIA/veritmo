package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

// imageFilesHaveSound is what the fake ffprobe says when asked whether a file has an audio stream.
var imageFilesHaveSound = true

func imageSetup(t *testing.T) {
	t.Helper()
	chdirTemp(t)
	os.WriteFile("m.safetensors", []byte("stub"), 0o644)
	os.MkdirAll("tmp", 0o755)
	os.MkdirAll("sources", 0o755)
	os.WriteFile(filepath.Join("sources", "photo.jpg"), []byte("jpeg one"), 0o644)
}

func runImageScenes(t *testing.T, scenes []config.Scene, manifest *cache.Manifest) (*runner.FakeRunner, *cache.Manifest, string) {
	t.Helper()
	cfg := &config.Config{
		Project:  "demo",
		Output:   config.Output{File: "out/demo.mp4"},
		Defaults: config.Defaults{Model: "m.safetensors", Voice: "v.onnx", Resolution: "1280x720", Sampler: "euler", Steps: 30, FPS: 30},
		Scenes:   scenes,
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		switch inv.Name {
		case "ffprobe":
			if slices.Contains(inv.Args, "-select_streams") { // does the file have sound? (a scene that keeps the sound of its clip asks)
				if !imageFilesHaveSound {
					return runner.ScriptedResult{Stdout: []byte(`{"streams":[]}`)}
				}
				return runner.ScriptedResult{Stdout: []byte(`{"streams":[{"sample_rate":"44100"}]}`)}
			}
			return runner.ScriptedResult{Stdout: []byte(`{"format":{"duration":"3.0"}}`)}
		case "piper":
			return runner.ScriptedResult{Stdout: []byte("RIFF....WAVE")}
		}
		return runner.ScriptedResult{}
	})
	var buf bytes.Buffer
	if manifest == nil {
		manifest = &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	}
	if _, err := runVideo(context.Background(), cfg, events.New(&buf, true), fr,
		ttsRunnerAdapter{r: fr}, assembleRunnerAdapter{r: fr},
		manifest, cache.NewOnlyFilter(""), false, nil, "tmp", "", nil, nil); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	return fr, manifest, buf.String()
}

func callNames(fr *runner.FakeRunner) string {
	var n []string
	for _, c := range fr.Calls() {
		n = append(n, c.Name)
	}
	return strings.Join(n, " ")
}

func TestImageScene_FitsThePictureInsteadOfRendering(t *testing.T) {
	imageSetup(t)
	fr, _, out := runImageScenes(t, []config.Scene{{ID: "a", Image: "photo.jpg", TTSText: "Hello.", Speed: 1.0, Motion: &config.Motion{Type: config.MotionRotateCW}}}, nil)
	if got := callNames(fr); got != "piper ffprobe ffmpeg ffmpeg ffmpeg" {
		t.Fatalf("invocations = %s: no sd for a given picture", got)
	}
	fit := strings.Join(fr.Calls()[2].Args, " ")
	if !strings.Contains(fit, "-i sources/photo.jpg") || !strings.Contains(fit, "scale=1280:720:force_original_aspect_ratio=increase,crop=1280:720") || !strings.HasSuffix(fit, "cache/scene_a.png") {
		t.Fatalf("fit = %s", fit)
	}
	clip := strings.Join(fr.Calls()[3].Args, " ")
	if !strings.Contains(clip, "-i cache/scene_a.png") || !strings.Contains(clip, "rotate=a=") {
		t.Fatalf("the clip uses the fitted picture and rotates it: %s", clip)
	}
	if !strings.Contains(out, `"phase":"render"`) || !strings.Contains(out, "cache/scene_a.png") {
		t.Fatalf("the fit is the render phase:\n%s", out)
	}
}

func TestImageScene_AMixedProjectCallsSDOnlyForPromptScenes(t *testing.T) {
	imageSetup(t)
	seed := 3
	fr, _, _ := runImageScenes(t, []config.Scene{
		{ID: "a", Image: "photo.jpg", TTSText: "One.", Speed: 1.0},
		{ID: "b", Prompt: "a city", TTSText: "Two.", Speed: 1.0, Seed: &seed},
	}, nil)
	sd := 0
	for _, c := range fr.Calls() {
		if c.Name == "sd" {
			sd++
		}
	}
	if sd != 1 {
		t.Fatalf("sd calls = %d: only the prompt scene renders (%s)", sd, callNames(fr))
	}
}

func TestImageScene_CachedUntilThePictureChanges(t *testing.T) {
	imageSetup(t)
	scenes := []config.Scene{{ID: "a", Image: "photo.jpg", TTSText: "Hello.", Speed: 1.0}}
	_, m, _ := runImageScenes(t, scenes, nil)
	fr, m, out := runImageScenes(t, scenes, m)
	if !strings.Contains(out, `"type":"skipped","scene_id":"a","phase":"render"`) || strings.Contains(callNames(fr), "ffmpeg ffmpeg ffmpeg") {
		t.Fatalf("unchanged must be cached: %s\n%s", callNames(fr), out)
	}
	// the prompt of a scene with a picture does not matter
	scenes[0].Prompt = "irrelevant now"
	_, m, out = runImageScenes(t, scenes, m)
	if !strings.Contains(out, `"type":"skipped","scene_id":"a","phase":"render"`) {
		t.Fatalf("editing the prompt must not re-fit:\n%s", out)
	}
	os.WriteFile(filepath.Join("sources", "photo.jpg"), []byte("another picture"), 0o644)
	fr, _, out = runImageScenes(t, scenes, m)
	if strings.Contains(out, `"type":"skipped","scene_id":"a","phase":"render"`) || !strings.Contains(callNames(fr), "ffmpeg") {
		t.Fatalf("a replaced picture must be fitted again:\n%s", out)
	}
}

func TestImageScene_PreflightNeedsSDOnlyWhenSomeSceneRenders(t *testing.T) {
	has := func(scenes ...config.Scene) bool {
		cfg := &config.Config{Output: config.Output{Mode: config.ModeVideo}, Scenes: scenes}
		for _, b := range RequiredBinariesFor(cfg, "") {
			if b == "sd" {
				return true
			}
		}
		return false
	}
	if has(config.Scene{ID: "a", Image: "p.jpg"}, config.Scene{ID: "b", Image: "q.png"}) {
		t.Fatal("every scene has a picture: sd is not needed")
	}
	if !has(config.Scene{ID: "a", Image: "p.jpg"}, config.Scene{ID: "b", Prompt: "x"}) {
		t.Fatal("a prompt scene needs sd")
	}
	if !has() {
		t.Fatal("no scenes keeps the old requirements")
	}
}

// --- img2img -----------------------------------------------------------------

func runInitImages(t *testing.T, scenes []config.Scene, manifest *cache.Manifest) (*runner.FakeRunner, *cache.Manifest, string) {
	t.Helper()
	cfg := &config.Config{
		Project:  "proj",
		Output:   config.Output{Mode: config.ModeImages},
		Defaults: config.Defaults{Model: "m.safetensors", Resolution: "512x512", Sampler: "euler", Steps: 20},
		Scenes:   scenes,
	}
	fr := fakeSD(t)
	var buf bytes.Buffer
	if manifest == nil {
		manifest = &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	}
	final, err := runImages(context.Background(), cfg, events.New(&buf, true), fr, manifest, cache.NewOnlyFilter(""), false, nil, RandomSeed, "", nil, nil)
	if err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	return fr, manifest, final
}

func TestInitImage_FittedOnceThenEveryVariantStartsFromIt(t *testing.T) {
	imageSetup(t)
	three, seed, strength := 3, 10, 0.4
	fr, _, final := runInitImages(t, []config.Scene{{ID: "hero", Prompt: "watercolor", Seed: &seed, Variants: &three, InitImage: "photo.jpg", Strength: &strength}}, nil)
	var names []string
	for _, c := range fr.Calls() {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, " "); got != "ffmpeg sd sd sd" {
		t.Fatalf("invocations = %s: one fit, then a render per variant", got)
	}
	fit := strings.Join(fr.Calls()[0].Args, " ")
	if !strings.Contains(fit, "-i sources/photo.jpg") || !strings.Contains(fit, "crop=512:512") || !strings.HasSuffix(fit, "cache/scene_hero.init.png") {
		t.Fatalf("fit = %s", fit)
	}
	seeds := map[string]bool{}
	for _, c := range fr.Calls()[1:] {
		a := strings.Join(c.Args, " ")
		if !strings.Contains(a, "-i cache/scene_hero.init.png --strength 0.4") {
			t.Fatalf("sd = %s", a)
		}
		seeds[argAfter(c.Args, "-s")] = true
	}
	if len(seeds) != 3 {
		t.Fatalf("each variant has its own seed: %v", seeds)
	}
	data, _ := os.ReadFile(final)
	var m struct {
		Images []struct {
			InitImage string   `json:"init_image"`
			Strength  *float64 `json:"strength"`
		}
	}
	json.Unmarshal(data, &m)
	if len(m.Images) != 3 || m.Images[0].InitImage != "photo.jpg" || m.Images[0].Strength == nil || *m.Images[0].Strength != 0.4 {
		t.Fatalf("%+v", m.Images)
	}
}

func TestInitImage_CachedUntilThePictureOrTheStrengthChange(t *testing.T) {
	imageSetup(t)
	seed, half := 10, 0.5
	scene := config.Scene{ID: "a", Prompt: "p", Seed: &seed, InitImage: "photo.jpg", Strength: &half}
	_, m, _ := runInitImages(t, []config.Scene{scene}, nil)
	fr, m, _ := runInitImages(t, []config.Scene{scene}, m)
	if len(fr.Calls()) != 0 {
		t.Fatalf("unchanged must be cached: %v", callNames(fr))
	}
	os.WriteFile(filepath.Join("sources", "photo.jpg"), []byte("another picture"), 0o644)
	fr, m, _ = runInitImages(t, []config.Scene{scene}, m)
	if callNames(fr) != "ffmpeg sd" {
		t.Fatalf("a replaced picture re-renders: %s", callNames(fr))
	}
	other := 0.9
	scene.Strength = &other
	fr, _, _ = runInitImages(t, []config.Scene{scene}, m)
	if callNames(fr) != "ffmpeg sd" {
		t.Fatalf("a new strength re-renders: %s", callNames(fr))
	}
}

func TestInitImage_AVideoSceneRendersFromItAndFeedsTheClip(t *testing.T) {
	imageSetup(t)
	seed := 3
	fr, _, _ := runImageScenes(t, []config.Scene{{ID: "a", Prompt: "oil painting", InitImage: "photo.jpg", TTSText: "Hello.", Speed: 1.0, Seed: &seed}}, nil)
	if got := callNames(fr); got != "piper ffprobe ffmpeg sd ffmpeg ffmpeg" {
		t.Fatalf("invocations = %s", got)
	}
	if sd := strings.Join(fr.Calls()[3].Args, " "); !strings.Contains(sd, "-i cache/scene_a.init.png --strength 0.6") {
		t.Fatalf("sd = %s", sd)
	}
}

func TestInitImage_ImagesModePreflightNeedsFFmpeg(t *testing.T) {
	cfg := &config.Config{Output: config.Output{Mode: config.ModeImages}, Scenes: []config.Scene{{ID: "a", Prompt: "p", InitImage: "p.jpg"}}}
	has := func(c *config.Config) bool {
		for _, b := range RequiredBinariesFor(c, "") {
			if b == "ffmpeg" {
				return true
			}
		}
		return false
	}
	if !has(cfg) {
		t.Fatal("the fit needs ffmpeg")
	}
	cfg.Scenes[0].InitImage = ""
	if has(cfg) {
		t.Fatal("images mode alone does not need ffmpeg")
	}
}

// --- Ideogram edit with several references ----------------------------------------------------

func runIdeogramEdit(t *testing.T, refs []string, manifest *cache.Manifest) (*runner.FakeRunner, *cache.Manifest) {
	t.Helper()
	seed := 7
	cfg := &config.Config{
		Project: "proj",
		Output:  config.Output{Mode: config.ModeImages},
		Defaults: config.Defaults{Resolution: "1024x576", Sampler: "euler", Steps: 12,
			ModelSet: &config.ModelSet{Ideogram: true, Edit: true, DiffusionModel: "models/i.gguf", LLM: "models/q.gguf", VAE: "models/v.safetensors"}},
		Scenes: []config.Scene{{ID: "duo", Prompt: "the girl of the first image and the man of the second image on a stage", InitImage: "photo.jpg", RetouchRefs: refs, Seed: &seed}},
	}
	fr := fakeSD(t)
	var buf bytes.Buffer
	if manifest == nil {
		manifest = &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	}
	if _, err := runImages(context.Background(), cfg, events.New(&buf, true), fr, manifest, cache.NewOnlyFilter(""), false, nil, RandomSeed, "", nil, nil); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	return fr, manifest
}

func TestIdeogramEdit_EveryReferenceIsFittedWithoutCroppingAndReachesTheOwnBinaryInOrder(t *testing.T) {
	imageSetup(t)
	os.WriteFile(filepath.Join("sources", "ana.png"), []byte("ana"), 0o644)
	os.WriteFile(filepath.Join("sources", "luis.png"), []byte("luis"), 0o644)
	fr, _ := runIdeogramEdit(t, []string{"ana.png", "luis.png"}, nil)
	if got := callNames(fr); got != "ffprobe ffmpeg ffmpeg ffmpeg sd-ideogram" {
		t.Fatalf("invocations = %s: the size of the picture is read, the picture and its two references are fitted, then the Ideogram build runs", got)
	}
	for i, name := range []string{"ana.png", "luis.png"} {
		fit := strings.Join(fr.Calls()[2+i].Args, " ")
		if !strings.Contains(fit, "-i sources/"+name) || strings.Contains(fit, "crop") || !strings.HasSuffix(fit, "cache/scene_duo.ref"+string(rune('1'+i))+".png") {
			t.Errorf("fit of %s = %s", name, fit)
		}
	}
	sd := strings.Join(fr.Calls()[4].Args, " ")
	if !strings.Contains(sd, "-r cache/scene_duo.init.png -r cache/scene_duo.ref1.png -r cache/scene_duo.ref2.png") {
		t.Errorf("references in order: %s", sd)
	}
}

func TestIdeogramEdit_ChangingAReferenceRedrawsAndAnUnchangedOneIsCached(t *testing.T) {
	imageSetup(t)
	os.WriteFile(filepath.Join("sources", "ana.png"), []byte("ana"), 0o644)
	_, m := runIdeogramEdit(t, []string{"ana.png"}, nil)
	fr, m := runIdeogramEdit(t, []string{"ana.png"}, m)
	if strings.Contains(callNames(fr), "sd-ideogram") {
		t.Fatalf("unchanged must be cached: %s", callNames(fr))
	}
	os.WriteFile(filepath.Join("sources", "ana.png"), []byte("another ana"), 0o644)
	fr, _ = runIdeogramEdit(t, []string{"ana.png"}, m)
	if !strings.Contains(callNames(fr), "sd-ideogram") {
		t.Fatalf("a replaced reference redraws: %s", callNames(fr))
	}
}

func TestIdeogram_PreflightAsksForItsOwnBinaryOnlyWhenItDraws(t *testing.T) {
	ms := &config.ModelSet{Ideogram: true, Edit: true, DiffusionModel: "i", LLM: "q", VAE: "v"}
	img := &config.Config{Output: config.Output{Mode: config.ModeImages}, Defaults: config.Defaults{ModelSet: ms}, Scenes: []config.Scene{{ID: "a", Prompt: "p", InitImage: "p.jpg"}}}
	if !slices.Contains(RequiredBinariesFor(img, ""), "sd-ideogram") {
		t.Error("an Ideogram project needs bin/sd-ideogram")
	}
	plain := &config.Config{Output: config.Output{Mode: config.ModeImages}, Defaults: config.Defaults{Model: "m.safetensors"}, Scenes: []config.Scene{{ID: "a", Prompt: "p"}}}
	if slices.Contains(RequiredBinariesFor(plain, ""), "sd-ideogram") {
		t.Error("another model does not")
	}
	vid := &config.Config{Output: config.Output{Mode: config.ModeVideo}, Defaults: config.Defaults{Model: "m.safetensors", Retouch: &config.Retouch{ModelSet: *ms}},
		Scenes: []config.Scene{{ID: "a", Prompt: "p"}}}
	if slices.Contains(RequiredBinariesFor(vid, ""), "sd-ideogram") {
		t.Error("an Ideogram retouch model nobody uses does not need its binary")
	}
	vid.Scenes[0].Retouch = "ana.png"
	if !slices.Contains(RequiredBinariesFor(vid, ""), "sd-ideogram") {
		t.Error("a scene that retouches with Ideogram does")
	}
}
