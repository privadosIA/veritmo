package workspace

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/config"
	"veritmo/internal/project/recipeimport"
)

// storyDataset is a dataset whose entry has `Motion:`: its scene animates and the file says nothing of the engine.
const storyDataset = `[["b01","Window","","a woman at a window, rain\nMotion: she turns her head slowly\nSilence: 3"]]`

// ltxOnThisMachine is what the server does with LTX 2.3 installed: it names the engine when the project does not and fills the files the project leaves out.
func ltxOnThisMachine(t *testing.T, repo string) func(*config.Config) ([]string, error) {
	t.Helper()
	files := map[string]string{"diffusion_model": "ltx-q4.gguf", "llm": "gemma.gguf", "vae": "ltx-vae.safetensors", "audio_vae": "ltx-audio.safetensors", "connectors": "ltx-connectors.safetensors"}
	if err := os.MkdirAll(filepath.Join(repo, "models", "video"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(repo, "models", "video", f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return func(cfg *config.Config) ([]string, error) {
		var notes []string
		a := cfg.Defaults.Animate
		if a == nil {
			a = &config.Animate{Engine: config.EngineLTX}
			cfg.Defaults.Animate = a
			notes = append(notes, "defaults.animate.engine was not set: "+config.EngineLTX)
		}
		for field, target := range map[string]*string{"diffusion_model": &a.DiffusionModel, "llm": &a.LLM, "vae": &a.VAE, "audio_vae": &a.AudioVAE, "connectors": &a.Connectors} {
			if *target == "" {
				*target = "models/video/" + files[field]
				notes = append(notes, "defaults.animate."+field+" was not set: "+*target)
			}
		}
		return notes, nil
	}
}

func previewOf(t *testing.T, s *testServer, content string) (previewResponse, []string) {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/preview", map[string]any{"content": content, "project": "con-movimiento"})
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	var resp struct {
		previewResponse
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp.previewResponse, resp.Warnings
}

// A dataset whose entries have Motion: brings the animation engine of this machine, so the project is created as the preview gave it.
func TestImport_ADatasetWithMotionBringsTheAnimationEngineOfThisMachine(t *testing.T) {
	s, projects := newProjectsServer(t)
	s.animation = ltxOnThisMachine(t, filepath.Dir(projects))

	resp, warnings := previewOf(t, s, storyDataset)
	if strings.Contains(resp.YAML, "# animate:") || !strings.Contains(resp.YAML, "\n  animate:\n    engine: ltx-2.3\n") {
		t.Fatalf("defaults.animate is not written:\n%s", resp.YAML)
	}
	if !strings.Contains(resp.YAML, "diffusion_model: models/video/ltx-q4.gguf") || strings.Contains(resp.YAML, "umt5") {
		t.Errorf("the files are not the installed engine's:\n%s", resp.YAML)
	}
	if got := strings.Join(warnings, "\n"); !strings.Contains(got, "defaults.animate.connectors was not set: models/video/ltx-connectors.safetensors") {
		t.Errorf("warnings do not say what was filled: %q", warnings)
	}

	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]any{"id": "con-movimiento", "yaml": resp.YAML})
	if rec.Code != http.StatusCreated {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
}

// With no engine that fits, the preview says which to install and leaves the example; the confirmation refuses with that said in words.
func TestImport_ADatasetWithMotionAndNoEngineNamesWhatToInstall(t *testing.T) {
	s, projects := newProjectsServer(t)
	const why = "no animation engine is installed that fits this machine: install LTX 2.3, MiniMax H3 or Wan 2.2"
	s.animation = func(*config.Config) ([]string, error) { return nil, errors.New(why) }

	resp, warnings := previewOf(t, s, storyDataset)
	if !strings.Contains(resp.YAML, "# animate:") {
		t.Errorf("the example block should stay commented:\n%s", resp.YAML)
	}
	if got := strings.Join(warnings, "\n"); !strings.Contains(got, why) {
		t.Errorf("warnings = %q", warnings)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]any{"id": "con-movimiento", "yaml": resp.YAML})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "install LTX 2.3") {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if entries, _ := os.ReadDir(projects); len(entries) != 0 {
		t.Errorf("a project was created: %v", entries)
	}
}

// A dataset without Motion: has no defaults.animate, as before, and the machine is not asked.
func TestImport_ADatasetWithoutMotionHasNoAnimation(t *testing.T) {
	s, _ := newProjectsServer(t)
	asked := false
	s.animation = func(*config.Config) ([]string, error) { asked = true; return nil, nil }

	resp, _ := previewOf(t, s, fixture(t, "demo_prompts.json"))
	if asked || strings.Contains(resp.YAML, "animate:") {
		t.Errorf("asked = %v, yaml:\n%s", asked, resp.YAML)
	}
}

// A ComfyUI workflow of LTX: the files its graph names get their path on this machine, the ones it leaves out come from the installed engine, and what it
// names itself stays.
func TestImportFile_AnLTXWorkflowGetsTheFilesOfTheInstalledEngine(t *testing.T) {
	s, projects := newProjectsServer(t)
	s.animation = ltxOnThisMachine(t, filepath.Dir(projects))
	raw, err := os.ReadFile(filepath.Join(repoRoot, "internal", "project", "comfyimport", "testdata", "ltx_i2v.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := postFile(t, s, raw, "application/json")
	if out.Code != http.StatusOK {
		t.Fatalf("status %d: %s", out.Code, out.Body)
	}
	var plan recipeimport.Plan
	if err := json.Unmarshal(out.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"diffusion_model: models/ltx-video-2b-v0.9.5.safetensors", "vae: models/video/ltx-vae.safetensors", "connectors: models/video/ltx-connectors.safetensors", "audio_vae: models/video/ltx-audio.safetensors"} {
		if !strings.Contains(plan.Again, want) {
			t.Errorf("again lacks %q:\n%s", want, plan.Again)
		}
	}
	if !strings.Contains(plan.Again, "llm: models/t5xxl_fp16.safetensors") {
		t.Errorf("what the graph names must stay (with its path):\n%s", plan.Again)
	}
	if len(plan.Notes) == 0 {
		t.Error("the plan does not say what was filled")
	}
}

// With LTX 2.3 not installed, the plan says so and keeps what the graph named.
func TestImportFile_AnLTXWorkflowWithoutTheEngineSaysSo(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.animation = func(*config.Config) ([]string, error) {
		return nil, errors.New("the animation engine ltx-2.3 is not installed on this machine")
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot, "internal", "project", "comfyimport", "testdata", "ltx_i2v.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := postFile(t, s, raw, "application/json")
	var plan recipeimport.Plan
	if err := json.Unmarshal(out.Body.Bytes(), &plan); err != nil || out.Code != http.StatusOK {
		t.Fatalf("status %d: %s (%v)", out.Code, out.Body, err)
	}
	if len(plan.Notes) != 1 || !strings.Contains(plan.Notes[0], "ltx-2.3 is not installed") {
		t.Errorf("notes = %q", plan.Notes)
	}
	if !strings.Contains(plan.Again, "diffusion_model: models/ltx-video-2b-v0.9.5.safetensors") {
		t.Errorf("again:\n%s", plan.Again)
	}
}

func TestSettleModelPaths_BareNamesGetTheirPlace(t *testing.T) {
	cfg := &config.Config{
		Defaults: config.Defaults{Model: "known.safetensors", Animate: &config.Animate{VAE: "models/video/x.safetensors", LoRAs: []config.LoRA{{File: "style.safetensors"}}}},
		Scenes:   []config.Scene{{Lora: "mine.safetensors"}},
	}
	lookup := func(f string) recipeimport.Info {
		if f == "known.safetensors" {
			return recipeimport.Info{Known: true, Path: "checkpoints/known.safetensors"}
		}
		return recipeimport.Info{}
	}
	if !settleModelPaths(cfg, lookup) {
		t.Fatal("nothing changed")
	}
	if cfg.Defaults.Model != "models/checkpoints/known.safetensors" || cfg.Defaults.Animate.VAE != "models/video/x.safetensors" ||
		cfg.Defaults.Animate.LoRAs[0].File != "models/loras/style.safetensors" || cfg.Scenes[0].Lora != "models/loras/mine.safetensors" {
		t.Errorf("cfg = %+v animate = %+v", cfg.Defaults, cfg.Defaults.Animate)
	}
	if settleModelPaths(cfg, lookup) {
		t.Error("a second pass changed paths that were already settled")
	}
}
