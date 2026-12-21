package music

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/pipeline"
)

const shotCheckYAML = `project: casting
output:
  mode: video
  file: out/casting.mp4
scenes:
  - id: s01
    prompt: a face
    silence_seconds: 4
    motion_prompt: 'Still. An off-screen male voice says: "Culpa". Then The person says clearly, in Spanish: "Fuiste tú, siempre has sido tú, desde el primer día".'
  - id: s02
    prompt: a face
    silence_seconds: 4
  - id: s03
    prompt: a face
    silence_seconds: 4
    motion_prompt: 'Still. The person says clearly, in English: "It was you.".'
`

func TestShotCheck_ReportsTheLineThatTheClipCutsAndTheOnesWithoutClip(t *testing.T) {
	s, _ := newProjectsServer(t)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]string{"id": "casting", "yaml": shotCheckYAML})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	fr := whisperSetup(t, s, true, `{"result":{"language":"es"},"transcription":[
 {"offsets":{"from":0,"to":1000},"text":" Culpa."},
 {"offsets":{"from":1500,"to":4000},"text":" Fuiste tú, siempre has sido tú, desde el"}]}`)
	clips := filepath.Join(s.Workspace.ProjectDir("casting"), filepath.FromSlash(pipeline.KeptClipsDir))
	if err := os.MkdirAll(clips, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clips, "s01.mp4"), []byte("clip"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, body := postJSON(s, "/api/projects/casting/shot-check", ``)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	var a struct {
		Checked  int      `json:"checked"`
		Problems []string `json:"problems"`
		NoClip   []string `json:"no_clip"`
	}
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		t.Fatal(err)
	}
	if a.Checked != 1 || len(a.Problems) != 1 || !strings.Contains(a.Problems[0], "cut at its end") || !strings.Contains(a.Problems[0], "s01") || len(a.NoClip) != 1 || a.NoClip[0] != "s03" {
		t.Fatalf("%s", body)
	}
	var cut bool
	for _, c := range fr.Calls() {
		if c.Name == "ffmpeg" && strings.Contains(strings.Join(c.Args, " "), "-t 4.000") {
			cut = true
		}
	}
	if !cut {
		t.Error("the audio of a clip must be limited to the length of its scene")
	}
}

func TestShotCheck_NeedsWhisperAndAProject(t *testing.T) {
	s, _ := newProjectsServer(t)
	if code, _ := postJSON(s, "/api/projects/ghost/shot-check", ``); code != http.StatusNotFound {
		t.Errorf("unknown project: %d", code)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]string{"id": "casting", "yaml": shotCheckYAML})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	whisperSetup(t, s, false, ``)
	if code, body := postJSON(s, "/api/projects/casting/shot-check", ``); code != http.StatusServiceUnavailable {
		t.Errorf("without the model: %d %s", code, body)
	}
}
