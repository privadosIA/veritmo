package generation

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"veritmo/internal/project/config"
)

const shotPromptText = `DURATION: 12 seconds, one continuous take.
SUBJECT: A woman.
FRAMING AND CAMERA: Fixed close-up on her face.
LIGHTING AND LOOK: Soft light from the left.
AUDIO: A male casting director off-screen, low-fidelity radio texture. No music.
SEQUENCE:
[0-6s]
00:00 — Off-screen radio voice: "Pride."
00:01 — She shows pride.
00:03 — She says: "It was you."
[6-12s]
00:06 — Off-screen radio voice: "Guilt."
00:09 — She says: "It was you."
RESTRICTIONS: NO camera movement; NO music`

func shotServer(t *testing.T) *testServer {
	e := catalogEntryByID(t, idLTX)
	e.Installed = true
	return genServer(t, []catalogEntry{e})
}

type shotAnswer struct {
	Entries   [][4]string              `json:"entries"`
	Mode      string                   `json:"mode"`
	Clips     []struct{ Scene string } `json:"clips"`
	UsedModel bool                     `json:"used_model"`
	Warnings  []string                 `json:"warnings"`
	Blocking  []string                 `json:"blocking"`
}

func convertShot(t *testing.T, s *testServer, body map[string]any) shotAnswer {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/shot-prompt", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("convert: %d %s", rec.Code, rec.Body)
	}
	var out shotAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestShotPromptBecomesADatasetThatTheImportTakes(t *testing.T) {
	s := shotServer(t)
	out := convertShot(t, s, map[string]any{"text": shotPromptText, "subject_image": "subject.png"})
	if out.Mode != "video" || len(out.Clips) < 3 || len(out.Entries) != len(out.Clips) || out.UsedModel || len(out.Blocking) != 0 {
		t.Fatalf("answer: %+v", out)
	}
	for i, e := range out.Entries {
		if e[0] != out.Clips[i].Scene || !strings.Contains(e[3], "\nDuration: ") || !strings.Contains(e[3], "\nSpeech: model") {
			t.Errorf("entry %d: %q", i, e)
		}
	}
	// nothing was created
	if s.Workspace.ProjectExists("casting") {
		t.Fatal("the conversion created a project")
	}

	// the dataset goes through the import like any other, with the picture of the subject
	content, _ := json.Marshal(out.Entries)
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nfake"))
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/preview", map[string]any{"content": string(content), "project": "casting", "pictures": map[string]string{"subject.png": png}})
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	var pv struct {
		YAML     string   `json:"yaml"`
		Imported int      `json:"imported"`
		Rejected int      `json:"rejected"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pv); err != nil {
		t.Fatal(err)
	}
	if pv.Imported != len(out.Entries) || pv.Rejected != 0 {
		t.Fatalf("preview: %+v", pv)
	}
	cfg, err := config.LoadBytes([]byte(pv.YAML))
	if err != nil {
		t.Fatalf("the yaml does not load: %v\n%s", err, pv.YAML)
	}
	if a := cfg.Defaults.Animate; a == nil || !a.IsLTX() || !a.ModelAudio || !a.ModelAudioSpeech {
		t.Fatalf("the model must speak: %+v", a)
	}
	if strings.Contains(strings.Join(pv.Warnings, "|"), "not in pictures") {
		t.Errorf("the picture was given: %v", pv.Warnings)
	}
	// the stack of this test has no generation family in its workspace host: what the real server's preview writes into defaults.animate (the files of the
	// engine) is written here with the same call
	var full config.Config
	if err := yaml.Unmarshal([]byte(pv.YAML), &full); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CompleteAnimation(&full); err != nil {
		t.Fatal(err)
	}
	completed, err := yaml.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	pv.YAML = string(completed)
	rec = doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]any{"id": "casting", "yaml": pv.YAML, "pictures": map[string]string{"subject.png": png}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("confirm: %d %s\n%s", rec.Code, rec.Body, pv.YAML)
	}
	if _, err := os.Stat(filepath.Join(s.Workspace.SourcesDir("casting"), "subject.png")); err != nil {
		t.Fatalf("the picture is not in the sources: %v", err)
	}
}

func TestShotPromptDatasetWithoutThePictureIsRefusedByTheConfirmation(t *testing.T) {
	s := shotServer(t)
	out := convertShot(t, s, map[string]any{"text": shotPromptText, "subject_image": "subject.png", "continuity": "chain"})
	content, _ := json.Marshal(out.Entries)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/preview", map[string]any{"content": string(content), "project": "casting"})
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	var pv struct {
		YAML     string   `json:"yaml"`
		Warnings []string `json:"warnings"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pv)
	if !strings.Contains(strings.Join(pv.Warnings, "|"), "subject.png, which is not in pictures") {
		t.Errorf("the preview does not say the picture is missing: %v", pv.Warnings)
	}
	rec = doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]any{"id": "casting", "yaml": pv.YAML})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("the picture is named by a scene and not given: %d %s", rec.Code, rec.Body)
	}
	if s.Workspace.ProjectExists("casting") {
		t.Fatal("a refused project was left behind")
	}
}

func TestShotPromptBlocksALineLongerThanAClipButAnswersTheEntries(t *testing.T) {
	s := shotServer(t)
	long := strings.TrimSpace(strings.Repeat("palabra ", 25))
	text := "SEQUENCE:\n[0-10s]\n00:00 — She says: \"" + long + "\"\n"
	out := convertShot(t, s, map[string]any{"text": text})
	if len(out.Blocking) != 1 || len(out.Entries) == 0 {
		t.Fatalf("blocking %v, entries %d", out.Blocking, len(out.Entries))
	}
}

func TestShotPromptFreeTextGoesThroughTheAssistant(t *testing.T) {
	s := shotServer(t)
	s.ShotPromptWriter = func(ctx context.Context, text string) (string, error) {
		return `{"duration": 6, "blocks": [{"start": 0, "end": 6, "events": [{"at": 0.5, "kind": "subject", "text": "Hello there."}]}]}`, nil
	}
	out := convertShot(t, s, map[string]any{"text": "a woman greets the camera"})
	if !out.UsedModel || !strings.Contains(strings.Join(out.Warnings, "|"), "assistant") {
		t.Fatalf("%+v", out)
	}

	s.ShotPromptWriter = func(ctx context.Context, text string) (string, error) { return `{"blocks": []}`, nil }
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/shot-prompt", map[string]any{"text": "a woman greets the camera"})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("an invalid reading is a 422: %d %s", rec.Code, rec.Body)
	}
}

func TestShotPromptRefusesBadInput(t *testing.T) {
	s := shotServer(t)
	for name, body := range map[string]map[string]any{
		"empty":          {"text": " "},
		"bad picture":    {"text": shotPromptText, "subject_image": "../x.png"},
		"bad offscreen":  {"text": shotPromptText, "offscreen": "loud"},
		"bad language":   {"text": shotPromptText, "language": "fr"},
		"bad continuity": {"text": shotPromptText, "continuity": "zigzag"},
	} {
		if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/shot-prompt", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

func TestShotPromptContinuity(t *testing.T) {
	s := shotServer(t)
	// the test machine may have no editing model: then keyframes fall back to the chain, and the warning says so
	chain := convertShot(t, s, map[string]any{"text": shotPromptText, "subject_image": "subject.png", "continuity": "chain"})
	if !strings.Contains(chain.Entries[1][3], "\nAfter: s01\n") {
		t.Errorf("chain: %s", chain.Entries[1][3])
	}
	def := convertShot(t, s, map[string]any{"text": shotPromptText, "subject_image": "subject.png"})
	e := def.Entries[0][3]
	if !strings.Contains(e, "\nEnds on: s02") && !strings.Contains(strings.Join(def.Warnings, "|"), "keyframes need") {
		t.Errorf("default: %s\n%v", e, def.Warnings)
	}
}
