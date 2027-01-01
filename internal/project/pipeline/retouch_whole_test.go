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

// ideogramRetouchProject is a project whose scene redraws a cast member's reference with Ideogram at 1024x560, with a 768x768 full-length reference.
func ideogramRetouchProject(t *testing.T, ideogram bool) *config.Config {
	t.Helper()
	imageSetup(t)
	for _, f := range []string{"kontext.gguf", "i.gguf", "q.gguf", "v.safetensors", "ae.safetensors", "clip_l.safetensors", "t5.safetensors", "v.onnx"} {
		os.WriteFile(f, []byte("stub"), 0o644)
	}
	os.WriteFile("v.onnx.json", []byte("{}"), 0o644)
	os.WriteFile(filepath.Join("sources", "luna.png"), []byte("luna"), 0o644)
	seed := 5
	cfg := retouchProject([]config.Scene{{ID: "a", Prompt: "Redraw this person in a studio", Retouch: "luna.png", TTSText: "Hello.", Speed: 1, Seed: &seed}})
	if ideogram {
		cfg.Defaults.Retouch = &config.Retouch{ModelSet: config.ModelSet{Ideogram: true, DiffusionModel: "i.gguf", LLM: "q.gguf", VAE: "v.safetensors"}, Steps: 12, Resolution: "1024x560"}
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func fitOfInit(t *testing.T, cfg *config.Config) string {
	t.Helper()
	fr, _ := runRetouch(t, cfg, nil)
	for _, c := range fr.Calls() {
		if c.Name == "ffmpeg" && strings.HasSuffix(strings.Join(c.Args, " "), "cache/scene_a.init.png") {
			return strings.Join(c.Args, " ")
		}
	}
	t.Fatalf("the reference was not fitted: %v", fr.Calls())
	return ""
}

// The reference of an Ideogram retouch is looked at whole: a 768x768 full-length picture cropped to the 768x416 of the scene lost her head, and the model
// drew another face in every piece (videoclip2).
func TestRetouch_AnIdeogramReferenceIsKeptWholeNotCropped(t *testing.T) {
	fit := fitOfInit(t, ideogramRetouchProject(t, true))
	if strings.Contains(fit, "crop") || !strings.Contains(fit, "force_original_aspect_ratio=decrease") || !strings.Contains(fit, "'min(iw,1024)'") {
		t.Errorf("the reference must keep its proportions, at most 1024 on a side (the retouch's size): %s", fit)
	}
}

// The other editing models keep what they had.
func TestRetouch_AnotherEditingModelKeepsFittingTheReferenceToTheScene(t *testing.T) {
	fit := fitOfInit(t, ideogramRetouchProject(t, false))
	if !strings.Contains(fit, "crop=") {
		t.Errorf("a Kontext reference is still fitted to the scene: %s", fit)
	}
}

// A picture drawn with the cropped reference is not the one drawn with the whole one: the key changes for Ideogram only.
func TestRetouch_TheKeyOfAnIdeogramPictureSaysTheReferenceIsWhole(t *testing.T) {
	cfg := ideogramRetouchProject(t, true)
	view, drawn := cfg.RetouchView(cfg.Scenes[0])
	p, err := SceneImageParamsAt(view, drawn, 5, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.RefFit != "whole" {
		t.Fatalf("RefFit = %q, want whole", p.RefFit)
	}
	old := p
	old.RefFit = ""
	if cache.ImageHash(p) == cache.ImageHash(old) {
		t.Error("a picture made with the cropped reference would be taken for this one")
	}
	kon := ideogramRetouchProject(t, false)
	view, drawn = kon.RetouchView(kon.Scenes[0])
	if p, err := SceneImageParamsAt(view, drawn, 5, 0, ""); err != nil || p.RefFit != "" {
		t.Errorf("Kontext: RefFit = %q, err %v, want none (its hashes do not change)", p.RefFit, err)
	}
}

// A scene with retouch in a project without defaults.retouch (one that skipped validation) says it is drawn without the reference.
func TestRetouch_WithoutDefaultsRetouchTheSceneSaysItIsDrawnWithoutIt(t *testing.T) {
	cfg := ideogramRetouchProject(t, true)
	cfg.Defaults.Retouch = nil
	fr := runner.NewFakeRunner()
	var buf bytes.Buffer
	em := events.New(&buf, true)
	if _, err := drawScenePicture(context.Background(), fr, em, cfg, cfg.Scenes[0], "", 768, 416, "cache/scene_a.png", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"type":"warn"`) || !strings.Contains(buf.String(), "luna.png") {
		t.Errorf("no warning that the retouch is ignored:\n%s", buf.String())
	}
}
