package workspace

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

// importedAnswer opens a picture of A1111 (image to image, one LoRA) and returns the answer of the import.
func importedAnswer(t *testing.T, s *testServer, model string) map[string]any {
	t.Helper()
	params := "a lighthouse at dusk <lora:detail:0.6>\nNegative prompt: blurry\nSteps: 31, Sampler: Euler a, CFG scale: 7, Seed: 99, Size: 512x768, Denoising strength: 0.45, Model: " + model
	out := postFile(t, s, pictureWith(t, map[string]string{"parameters": params}), "image/png")
	if out.Code != http.StatusOK {
		t.Fatalf("import: %d %s", out.Code, out.Body)
	}
	return answerOf(t, out.Body.Bytes())
}

func TestTemplates_KeepListApplyDelete(t *testing.T) {
	s, projects := newProjectsServer(t)
	h := s.Handler()
	createProject(t, s, "demo")
	sources := filepath.Join(projects, "demo", "sources")
	if err := os.MkdirAll(sources, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sources, "me.png"), pictureWith(t, nil), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(projects, "..", "models", "loras"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projects, "..", "models", "loras", "detail.safetensors"), []byte("lora"), 0o644); err != nil {
		t.Fatal(err)
	}

	// keep
	answer := importedAnswer(t, s, "m")
	rec := doJSON(t, h, http.MethodPost, "/api/templates", map[string]any{"from_import": answer, "name": "Lighthouse img2img"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("keep: %d %s", rec.Code, rec.Body)
	}
	var kept templateView
	if err := json.Unmarshal(rec.Body.Bytes(), &kept); err != nil {
		t.Fatal(err)
	}
	if kept.ID != "lighthouse-img2img" || kept.Fields.Prompt == "" || len(kept.Inputs) != 1 || kept.Inputs[0].Role != "init_image" || len(kept.LoRAs) != 1 {
		t.Errorf("the template: %+v", kept)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/templates", map[string]any{"from_import": answer, "name": "lighthouse img2img"}); rec.Code != http.StatusConflict {
		t.Errorf("the same name: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/templates", map[string]any{"from_import": answer, "name": "lighthouse img2img", "replace": true}); rec.Code != http.StatusCreated {
		t.Errorf("replace: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/templates", map[string]any{"from_import": map[string]any{"again": ""}, "name": "empty"}); rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
		t.Errorf("nothing to keep: %d", rec.Code)
	}

	// list
	var list struct {
		Items []templateView `json:"items"`
		Total int            `json:"total"`
	}
	if code := getJSON(t, s, "/api/templates", &list); code != http.StatusOK || list.Total != 1 || list.Items[0].ID != "lighthouse-img2img" {
		t.Fatalf("list: %d %+v", code, list)
	}

	// apply: the picture is asked for
	apply := func(body map[string]any) *httptest.ResponseRecorder {
		return doJSON(t, h, http.MethodPost, "/api/projects/demo/scenes/from-template", body)
	}
	if rec := apply(map[string]any{"template": "lighthouse-img2img"}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "init_image") {
		t.Errorf("a template that asks for a picture: %d %s", rec.Code, rec.Body)
	}
	rec = apply(map[string]any{"template": "lighthouse-img2img", "values": map[string]any{"prompt": "a castle in the fog", "inputs": map[string]string{"init_image": "me.png"}}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body)
	}
	raw := definitionOf(t, s, "demo")
	cfg, err := config.LoadBytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	var made *config.Scene
	for i := range cfg.Scenes {
		if cfg.Scenes[i].ID == "lighthouse-img2img-2" {
			made = &cfg.Scenes[i]
		}
	}
	if made == nil {
		t.Fatalf("the scene is not in the project: %s", raw)
	}
	if made.Prompt != "a castle in the fog" || made.NegativePrompt != "blurry" || made.InitImage != "me.png" || made.Strength == nil || *made.Strength != 0.45 ||
		len(made.LoRAs) != 1 || made.LoRAs[0].File != "models/loras/detail.safetensors" {
		t.Errorf("the scene keeps the template's settings and takes the new values: %+v", made)
	}
	if made.Seed == nil || *made.Seed != 99 || made.Render == nil || made.Render.Steps != 31 {
		t.Errorf("settings: seed %v render %+v", made.Seed, made.Render)
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["scene"] != "lighthouse-img2img-2" {
		t.Errorf("answer: %v", resp)
	}

	// a second one with a chosen id; an id in use is a conflict
	if rec := apply(map[string]any{"template": "lighthouse-img2img", "scene_id": "mine", "values": map[string]any{"inputs": map[string]string{"init_image": "me.png"}}}); rec.Code != http.StatusCreated {
		t.Errorf("chosen id: %d %s", rec.Code, rec.Body)
	}
	if rec := apply(map[string]any{"template": "lighthouse-img2img", "scene_id": "mine", "values": map[string]any{"inputs": map[string]string{"init_image": "me.png"}}}); rec.Code != http.StatusConflict {
		t.Errorf("id in use: %d", rec.Code)
	}
	if rec := apply(map[string]any{"template": "nope"}); rec.Code != http.StatusNotFound {
		t.Errorf("unknown template: %d", rec.Code)
	}
	// a picture that is not in the project's sources is refused by the same validation as any save, and nothing is added
	before := definitionOf(t, s, "demo")
	if rec := apply(map[string]any{"template": "lighthouse-img2img", "scene_id": "ghost", "values": map[string]any{"inputs": map[string]string{"init_image": "nothere.png"}}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a missing picture: %d %s", rec.Code, rec.Body)
	}
	if after := definitionOf(t, s, "demo"); string(after) != string(before) {
		t.Error("a refused scene changed the definition")
	}

	// delete
	if rec := doJSON(t, h, http.MethodDelete, "/api/templates/lighthouse-img2img", nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodDelete, "/api/templates/lighthouse-img2img", nil); rec.Code != http.StatusNotFound {
		t.Errorf("delete again: %d", rec.Code)
	}
}

// The settings the template was made with are told when the project has others, and copied only when asked.
func TestTemplates_ProjectSettingsDifferAndAreCopiedOnRequest(t *testing.T) {
	s, projects := newProjectsServer(t)
	h := s.Handler()
	createProject(t, s, "demo")
	if err := os.WriteFile(filepath.Join(projects, "demo", "..", "..", "models", "other.safetensors"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	params := "a cat\nSteps: 31, Sampler: Euler a, CFG scale: 7, Seed: 1, Size: 512x768, Model: other"
	out := postFile(t, s, pictureWith(t, map[string]string{"parameters": params}), "image/png")
	if rec := doJSON(t, h, http.MethodPost, "/api/templates", map[string]any{"from_import": answerOf(t, out.Body.Bytes()), "name": "cat"}); rec.Code != http.StatusCreated {
		t.Fatalf("keep: %d %s", rec.Code, rec.Body)
	}
	rec := doJSON(t, h, http.MethodPost, "/api/projects/demo/scenes/from-template", map[string]any{"template": "cat"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body)
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	differ, _ := resp["defaults_differ"].([]any)
	if len(differ) == 0 || resp["defaults_applied"] != false {
		t.Errorf("the project's settings differ and were not copied: %v", resp)
	}
	rec = doJSON(t, h, http.MethodPost, "/api/projects/demo/scenes/from-template", map[string]any{"template": "cat", "with_defaults": true})
	if rec.Code != http.StatusCreated {
		t.Fatalf("with defaults: %d %s", rec.Code, rec.Body)
	}
	cfg, err := config.LoadBytes(definitionOf(t, s, "demo"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Defaults.Model != "models/other.safetensors" || cfg.Defaults.Steps != 31 || cfg.Defaults.Sampler != "euler_a" {
		t.Errorf("the template's settings are the project's: %+v", cfg.Defaults)
	}
}

// definitionOf is the definition of a project as the API gives it.
func definitionOf(t *testing.T, s *testServer, id string) []byte {
	t.Helper()
	var got struct {
		YAML string `json:"yaml"`
	}
	if code := getJSON(t, s, "/api/projects/"+id+"/config", &got); code != http.StatusOK {
		t.Fatalf("config of %s: %d", id, code)
	}
	return []byte(got.YAML)
}
