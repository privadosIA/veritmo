package pipeline

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

func retouchProject(scenes []config.Scene) *config.Config {
	return &config.Config{
		Project: "demo",
		Output:  config.Output{File: "out/demo.mp4"},
		Defaults: config.Defaults{
			Model: "m.safetensors", Voice: "v.onnx", Resolution: "1280x720", Sampler: "euler", Steps: 30, FPS: 30,
			Retouch: &config.Retouch{ModelSet: config.ModelSet{DiffusionModel: "kontext.gguf", VAE: "ae.safetensors", ClipL: "clip_l.safetensors", T5XXL: "t5.safetensors"}, Steps: 12},
		},
		Scenes: scenes,
	}
}

func runRetouch(t *testing.T, cfg *config.Config, m *cache.Manifest) (*runner.FakeRunner, *cache.Manifest) {
	t.Helper()
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		switch inv.Name {
		case "ffprobe":
			return runner.ScriptedResult{Stdout: []byte(`{"format":{"duration":"3.0"}}`)}
		case "piper":
			return runner.ScriptedResult{Stdout: []byte("RIFF....WAVE")}
		}
		return runner.ScriptedResult{}
	})
	if m == nil {
		m = &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	}
	var buf bytes.Buffer
	if _, err := runVideo(context.Background(), cfg, events.New(&buf, true), fr,
		ttsRunnerAdapter{r: fr}, assembleRunnerAdapter{r: fr},
		m, cache.NewOnlyFilter(""), false, nil, "tmp", "", nil, nil); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	return fr, m
}

func sdCallOf(fr *runner.FakeRunner, scene string) string {
	for _, c := range fr.Calls() {
		if c.Name == "sd" && strings.Contains(strings.Join(c.Args, " "), "scene_"+scene+".png") {
			return strings.Join(c.Args, " ")
		}
	}
	return ""
}

// The first picture of a scene that redraws a cast member's reference is the editing model's output with the reference as its input; a scene without
// retouch is drawn by the project's model as before.
func TestRetouch_TheFirstPictureIsTheReferenceRedrawnByTheEditingModel(t *testing.T) {
	imageSetup(t)
	for _, f := range []string{"kontext.gguf", "ae.safetensors", "clip_l.safetensors", "t5.safetensors"} {
		os.WriteFile(f, []byte("stub"), 0o644)
	}
	os.WriteFile(filepath.Join("sources", "evan.png"), []byte("png one"), 0o644)
	os.WriteFile("v.onnx", []byte("stub"), 0o644)
	os.WriteFile("v.onnx.json", []byte("{}"), 0o644)
	seed := 5
	cfg := retouchProject([]config.Scene{
		{ID: "a", Prompt: "Put him on a rooftop at night", Retouch: "evan.png", TTSText: "Hello.", Speed: 1, Seed: &seed},
		{ID: "b", Prompt: "an empty rooftop", TTSText: "Hello.", Speed: 1, Seed: &seed},
	})
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	fr, _ := runRetouch(t, cfg, nil)
	a, b := sdCallOf(fr, "a"), sdCallOf(fr, "b")
	if a == "" || b == "" {
		t.Fatalf("both scenes must be drawn: a=%q b=%q", a, b)
	}
	for _, want := range []string{"kontext.gguf", "-r cache/scene_a.init.png", "--steps 12", "Put him on a rooftop at night"} {
		if !strings.Contains(a, want) {
			t.Errorf("the retouched scene's sd call lacks %q:\n%s", want, a)
		}
	}
	if strings.Contains(a, "m.safetensors") || strings.Contains(a, "--strength") {
		t.Errorf("the retouched scene must not use the drawing model or a strength:\n%s", a)
	}
	if strings.Contains(b, "kontext.gguf") || strings.Contains(b, "scene_b.init.png") || !strings.Contains(b, "m.safetensors") {
		t.Errorf("the other scene is drawn by the project's model, not retouched:\n%s", b)
	}
}

// The picture is cached until the reference changes (its content, not its name), and the retouched scene does not share it with a plain one.
func TestRetouch_CachedUntilTheReferenceChanges(t *testing.T) {
	imageSetup(t)
	for _, f := range []string{"kontext.gguf", "ae.safetensors", "clip_l.safetensors", "t5.safetensors"} {
		os.WriteFile(f, []byte("stub"), 0o644)
	}
	os.WriteFile(filepath.Join("sources", "evan.png"), []byte("png one"), 0o644)
	os.WriteFile("v.onnx", []byte("stub"), 0o644)
	os.WriteFile("v.onnx.json", []byte("{}"), 0o644)
	seed := 5
	cfg := retouchProject([]config.Scene{{ID: "a", Prompt: "Put him on a rooftop", Retouch: "evan.png", TTSText: "Hello.", Speed: 1, Seed: &seed}})
	_, m := runRetouch(t, cfg, nil)
	fr, m := runRetouch(t, cfg, m)
	if sdCallOf(fr, "a") != "" {
		t.Fatal("the picture was drawn again with nothing changed")
	}
	os.WriteFile(filepath.Join("sources", "evan.png"), []byte("png two"), 0o644)
	fr, _ = runRetouch(t, cfg, m)
	if sdCallOf(fr, "a") == "" {
		t.Fatal("a new reference must redraw the picture")
	}
	h1, _ := VideoImageHash(cfg, cfg.Scenes[0], ".")
	plain := cfg.Scenes[0]
	plain.Retouch = ""
	h2, _ := VideoImageHash(cfg, plain, ".")
	if h1 == h2 {
		t.Fatal("a retouched picture and a plain one with the same prompt must not share a cache key")
	}
}
