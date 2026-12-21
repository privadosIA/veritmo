package music

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/export"
)

// takesProject is a music project with a track of three takes (all exported) and two mixes that play them.
func takesProject(t *testing.T, s *testServer) {
	t.Helper()
	songProject(t, s, "one", "", [2]any{"ballad_v1", int64(7)}, [2]any{"ballad_v2", int64(8)}, [2]any{"ballad_v3", int64(9)})
	y := `project: one
output:
  mode: music
tracks:
  - id: ballad
    prompt: p
    variants: 3
mixes:
  - id: first
    clips:
      - {track: ballad, variant: 3}
      - {track: ballad}
  - id: second
    clips:
      - {track: ballad, variant: 2}
`
	if err := s.Workspace.SaveProjectDefinition("one", []byte(y), "save"); err != nil {
		t.Fatal(err)
	}
}

type libSongs struct {
	Songs []struct {
		TrackID string `json:"track_id"`
		Variant int    `json:"variant"`
		Best    bool   `json:"best"`
	} `json:"songs"`
}

func bestOfLibrary(t *testing.T, s *testServer) []int {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/library", nil)
	var lib libSongs
	if err := json.Unmarshal(rec.Body.Bytes(), &lib); err != nil {
		t.Fatal(err)
	}
	var best []int
	for _, sg := range lib.Songs {
		if sg.Best {
			best = append(best, sg.Variant)
		}
	}
	return best
}

func TestSongBest_MarksTheTakeInTheDefinitionAndTheLibrary(t *testing.T) {
	s, _ := newProjectsServer(t)
	takesProject(t, s)
	if got := bestOfLibrary(t, s); len(got) != 1 || got[0] != 0 {
		t.Fatalf("without a mark the first take is the best: %v", got)
	}
	rec := doJSON(t, s.Handler(), http.MethodPut, "/api/projects/one/songs/ballad/best", map[string]any{"variant": 1})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if def := definitionOf(t, s, "one"); !strings.Contains(def, "best: 2") {
		t.Fatalf("definition = %s", def)
	}
	if got := bestOfLibrary(t, s); len(got) != 1 || got[0] != 1 {
		t.Fatalf("library best = %v", got)
	}
	// marking is not deleting: the three takes are still there, and no clip moved
	if def := definitionOf(t, s, "one"); strings.Contains(def, "keep:") || !strings.Contains(def, "variant: 3") {
		t.Fatalf("definition = %s", def)
	}
}

func TestSongBest_Rejections(t *testing.T) {
	s, _ := newProjectsServer(t)
	takesProject(t, s)
	for name, tc := range map[string]struct {
		path string
		body any
		want int
	}{
		"no variant":    {"/api/projects/one/songs/ballad/best", map[string]any{}, http.StatusBadRequest},
		"out of range":  {"/api/projects/one/songs/ballad/best", map[string]any{"variant": 3}, http.StatusBadRequest},
		"negative":      {"/api/projects/one/songs/ballad/best", map[string]any{"variant": -1}, http.StatusBadRequest},
		"unknown track": {"/api/projects/one/songs/nope/best", map[string]any{"variant": 0}, http.StatusNotFound},
		"unknown":       {"/api/projects/nope/songs/ballad/best", map[string]any{"variant": 0}, http.StatusNotFound},
	} {
		if rec := doJSON(t, s.Handler(), http.MethodPut, tc.path, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, tc.want)
		}
	}
	if def := definitionOf(t, s, "one"); strings.Contains(def, "best:") {
		t.Fatalf("a refused request changed the definition: %s", def)
	}
}

func TestSongKeep_DeletesTheOthersKeepsTheNumberAndMovesTheClips(t *testing.T) {
	s, _ := newProjectsServer(t)
	takesProject(t, s)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/one/songs/ballad/1/keep", map[string]any{"confirm": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out struct {
		Kept    int   `json:"kept"`
		Deleted []int `json:"deleted"`
		Mixes   []struct {
			ID    string `json:"id"`
			Clips int    `json:"clips"`
		} `json:"mixes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Kept != 1 || len(out.Deleted) != 2 || out.Deleted[0] != 0 || out.Deleted[1] != 2 {
		t.Fatalf("answer = %+v", out)
	}
	// "first" had a clip on take 3 (moved) and one with no variant (follows the best): one change. "second" already played take 2: untouched.
	if len(out.Mixes) != 1 || out.Mixes[0].ID != "first" || out.Mixes[0].Clips != 1 {
		t.Fatalf("mixes touched = %+v", out.Mixes)
	}
	dir := filepath.Join(s.Workspace.ProjectDir("one"), "out", "one")
	for name, want := range map[string]bool{"ballad_v1.mp3": false, "ballad_v2.mp3": true, "ballad_v3.mp3": false} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != want {
			t.Errorf("%s exists = %v, want %v", name, err == nil, want)
		}
	}
	m, err := export.ReadMusicManifest(filepath.Join(dir, "manifest.json"))
	if err != nil || len(m.Tracks) != 1 || m.Tracks[0].Variant != 1 {
		t.Fatalf("manifest = %+v, %v", m.Tracks, err)
	}
	def := definitionOf(t, s, "one")
	if !strings.Contains(def, "best: 2") || !strings.Contains(def, "keep: true") || !strings.Contains(def, "variants: 3") {
		t.Fatalf("the kept take keeps its number and the track keeps its variants: %s", def)
	}
	if strings.Contains(def, "variant: 3") {
		t.Fatalf("a clip still names a deleted take: %s", def)
	}
	if got := bestOfLibrary(t, s); len(got) != 1 || got[0] != 1 {
		t.Fatalf("library best = %v", got)
	}
}

func TestSongKeep_NeedsConfirmationAndATakeThatExists(t *testing.T) {
	s, _ := newProjectsServer(t)
	takesProject(t, s)
	for name, tc := range map[string]struct {
		path string
		body any
		want int
	}{
		"no body":       {"/api/projects/one/songs/ballad/1/keep", map[string]any{}, http.StatusBadRequest},
		"not confirmed": {"/api/projects/one/songs/ballad/1/keep", map[string]any{"confirm": false}, http.StatusBadRequest},
		"out of range":  {"/api/projects/one/songs/ballad/3/keep", map[string]any{"confirm": true}, http.StatusBadRequest},
		"not a number":  {"/api/projects/one/songs/ballad/x/keep", map[string]any{"confirm": true}, http.StatusBadRequest},
		"unknown track": {"/api/projects/one/songs/nope/1/keep", map[string]any{"confirm": true}, http.StatusNotFound},
		"unknown":       {"/api/projects/nope/songs/ballad/1/keep", map[string]any{"confirm": true}, http.StatusNotFound},
	} {
		if rec := doJSON(t, s.Handler(), http.MethodPost, tc.path, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, tc.want)
		}
	}
	dir := filepath.Join(s.Workspace.ProjectDir("one"), "out", "one")
	for _, name := range []string{"ballad_v1.mp3", "ballad_v2.mp3", "ballad_v3.mp3"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("a refused request deleted %s", name)
		}
	}
	if def := definitionOf(t, s, "one"); strings.Contains(def, "keep:") {
		t.Fatalf("a refused request changed the definition: %s", def)
	}
}

func TestSongKeep_ATakeNotMadeYetCannotBeKept(t *testing.T) {
	s, _ := newProjectsServer(t)
	takesProject(t, s)
	// take 3 (variant 2) is in the definition but its entry is gone from the manifest
	m, _ := export.ReadMusicManifest(filepath.Join(s.Workspace.ProjectDir("one"), "out", "one", "manifest.json"))
	m.Tracks = m.Tracks[:2]
	if err := export.WriteMusicManifest(filepath.Join(s.Workspace.ProjectDir("one"), "out", "one", "manifest.json"), m); err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/one/songs/ballad/2/keep", map[string]any{"confirm": true})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if def := definitionOf(t, s, "one"); strings.Contains(def, "keep:") || strings.Contains(def, "best:") {
		t.Fatalf("the definition changed: %s", def)
	}
}
