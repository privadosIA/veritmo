package workspace

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

// A dataset of a take: two clips that start from the picture of the subject edited by the editing model and join each other, said by the video model.
const takeDataset = `[
["s01","Block 1","","redraw the person\nDuration: 4\nSeed: 4242\nSpeech: model in English\nEdit from: subject.png\nEnds on: s02\nMotion: close-up\nAction at 0: she frowns\nDialogue (The woman) at 1.5: \"It was you.\""],
["s02","Block 2","","redraw the person\nDuration: 4\nSeed: 4242\nSpeech: model in English\nEdit from: subject.png\nMotion: close-up"]
]`

var takePNG = base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nfake"))

func previewTake(t *testing.T, s *testServer, body map[string]any) (yaml string, warnings []string) {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/preview", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		YAML     string   `json:"yaml"`
		Warnings []string `json:"warnings"`
		Rejected int      `json:"rejected"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Rejected != 0 {
		t.Fatalf("rejected %d: %s", out.Rejected, rec.Body)
	}
	return out.YAML, out.Warnings
}

func TestImport_ATakeBringsTheEditingModelAndTheSizeOfItsClips(t *testing.T) {
	s, projects := newProjectsServer(t)
	s.animation = ltxOnThisMachine(t, filepath.Dir(projects))
	s.retouch = func(cfg *config.Config) ([]string, error) {
		cfg.Defaults.Retouch = &config.Retouch{ModelSet: config.ModelSet{Edit: true, DiffusionModel: "k.gguf", VAE: "v.st", ClipL: "c.st", T5XXL: "t.st"}, Resolution: "1024x560"}
		return []string{"defaults.retouch was not set: Kontext"}, nil
	}
	yaml, warnings := previewTake(t, s, map[string]any{"content": takeDataset, "project": "casting", "pictures": map[string]string{"subject.png": takePNG}})
	for _, want := range []string{"resolution: 768x416", "fps: 24", "end_from: s02", "retouch: subject.png", "frames: 97", "model_audio_speech: true", "edit: true", "resolution: 1024x560"} {
		if !strings.Contains(yaml, want) {
			t.Errorf("the project lacks %q:\n%s", want, yaml)
		}
	}
	if !strings.Contains(strings.Join(warnings, "|"), "defaults.retouch was not set") {
		t.Errorf("warnings: %v", warnings)
	}
	if strings.Contains(strings.Join(warnings, "|"), "not in pictures") {
		t.Errorf("the picture was given: %v", warnings)
	}
}

func TestImport_ATakeWithoutTheEditingModelSaysWhatToInstall(t *testing.T) {
	s, projects := newProjectsServer(t)
	s.animation = ltxOnThisMachine(t, filepath.Dir(projects))
	s.retouch = func(*config.Config) ([]string, error) {
		return nil, os.ErrNotExist
	}
	_, warnings := previewTake(t, s, map[string]any{"content": takeDataset, "project": "casting"})
	joined := strings.Join(warnings, "|")
	if !strings.Contains(joined, "file does not exist") || !strings.Contains(joined, "subject.png, which is not in pictures") {
		t.Errorf("warnings: %v", warnings)
	}
}

func TestImport_PicturesOfAnImportAreCheckedAndStored(t *testing.T) {
	s, _ := newProjectsServer(t)
	const dataset = `[["a","a","","a woman\nImage: subject.png"]]`
	yaml, _ := previewTake(t, s, map[string]any{"content": dataset, "project": "p", "pictures": map[string]string{"subject.png": takePNG}})
	if !strings.Contains(yaml, "image: subject.png") {
		t.Fatalf("yaml: %s", yaml)
	}
	// without the picture the confirmation refuses and leaves nothing
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]any{"id": "sin-foto", "yaml": yaml})
	if rec.Code != http.StatusUnprocessableEntity || s.ProjectExists("sin-foto") {
		t.Fatalf("no picture: %d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]any{"id": "con-foto", "yaml": yaml, "pictures": map[string]string{"subject.png": takePNG}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("with the picture: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(s.SourcesDir("con-foto"), "subject.png")); err != nil {
		t.Errorf("the picture is not in the sources: %v", err)
	}
	for name, pictures := range map[string]map[string]string{
		"a path":     {"../subject.png": takePNG},
		"not base64": {"subject.png": "%%%"},
		"empty":      {"subject.png": ""},
	} {
		for _, path := range []string{"/api/import/preview", "/api/import/confirm"} {
			body := map[string]any{"content": dataset, "id": "x-" + strings.ReplaceAll(name, " ", "-"), "yaml": yaml, "pictures": pictures}
			if rec := doJSON(t, s.Handler(), http.MethodPost, path, body); rec.Code != http.StatusBadRequest {
				t.Errorf("%s %s: %d %s", name, path, rec.Code, rec.Body)
			}
		}
	}
}
