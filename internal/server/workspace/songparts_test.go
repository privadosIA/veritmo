package workspace

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const songPartsDef = "project: faro\noutput: {mode: music}\ndefaults:\n  music:\n    synth_model: acestep-v15-sft-Q8_0.gguf\ntracks:\n  - id: song\n    prompt: folk ballad\n"

// partsProject is a music project with one song, in a server whose binaries are all "installed".
func partsProject(t *testing.T, def string) (*testServer, string) {
	t.Helper()
	s := newTestServer(t)
	s.look = func(name string) (string, error) { return "/fake/" + name, nil }
	createProject(t, s, "faro")
	models := filepath.Join(s.ProjectDir("faro"), "models", "music") // the files a music definition is checked against
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"acestep-v15-sft-Q8_0.gguf", "acestep-5Hz-lm-1.7B-Q8_0.gguf", "Qwen3-Embedding-0.6B-Q8_0.gguf", "vae-BF16.gguf"} {
		if err := os.WriteFile(filepath.Join(models, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SaveProjectDefinition("faro", []byte(def), "test"); err != nil {
		t.Fatal(err)
	}
	return s, "faro"
}

func TestEnsureSongParts_WritesAndRepeats(t *testing.T) {
	s, id := partsProject(t, songPartsDef)
	plan, previous, lerr := s.EnsureSongParts(id, "song", []string{"drums", "bass"}, 0)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if string(previous) != songPartsDef || !slices.Equal(plan.Tracks, []string{"song-vocals", "song-drums", "song-bass", "song-other"}) {
		t.Fatalf("previous=%q plan=%+v", previous, plan)
	}
	saved, _ := s.ProjectDefinition(id)
	if string(saved) != string(plan.Definition) {
		t.Error("the definition saved is not the one planned")
	}
	again, previous2, lerr := s.EnsureSongParts(id, "song", []string{"drums", "bass"}, 0)
	if lerr != nil || !again.Unchanged || previous2 != nil {
		t.Fatalf("a second time: %+v %v %v", again, previous2, lerr)
	}
	after, _ := s.ProjectDefinition(id)
	if string(after) != string(saved) {
		t.Error("the second time wrote something")
	}
}

func TestEnsureSongParts_Answers(t *testing.T) {
	s, id := partsProject(t, songPartsDef+"  - id: song-bass\n    prompt: mine\n")
	for _, c := range []struct {
		song  string
		parts []string
		want  int
	}{
		{"nope", []string{"drums"}, http.StatusNotFound},
		{"song", []string{"kazoo"}, http.StatusUnprocessableEntity},
		{"song", []string{"bass"}, http.StatusConflict},
	} {
		before, _ := s.ProjectDefinition(id)
		_, _, lerr := s.EnsureSongParts(id, c.song, c.parts, 0)
		if lerr == nil || lerr.Status != c.want {
			t.Errorf("%s %v: %+v, want %d", c.song, c.parts, lerr, c.want)
		}
		after, _ := s.ProjectDefinition(id)
		if string(after) != string(before) {
			t.Errorf("%s %v changed the definition", c.song, c.parts)
		}
	}
}

func TestEnsureSongParts_AMixOfThePersonIsNotTouched(t *testing.T) {
	s, id := partsProject(t, songPartsDef+"mixes:\n  - id: song-parts\n    clips: [{track: song}]\n")
	if _, _, lerr := s.EnsureSongParts(id, "song", []string{"drums"}, 0); lerr == nil || lerr.Status != http.StatusConflict {
		t.Fatalf("want 409, got %+v", lerr)
	}
}

// A definition that only says song_parts gets its tracks when a run is launched, and the run names them.
func TestLaunch_SongPartsGetTheirTracks(t *testing.T) {
	s, id := partsProject(t, songPartsDef+"    song_parts: [drums]\n")
	rn, _, lerr := s.Launch(id, RunRequest{Only: "song"})
	if lerr != nil {
		t.Fatal(lerr)
	}
	if rn.Only != "song,song-vocals,song-drums,song-bass,song-other,song-parts" {
		t.Errorf("only = %q", rn.Only)
	}
	cfg, err := s.ProjectConfig(id)
	if err != nil || len(cfg.PartTracks("song")) != 4 {
		t.Fatalf("the project after the launch: %v %v", cfg, err)
	}
	if _, err := os.Stat(filepath.Join(s.ProjectDir(id), "scenes.yaml")); err != nil {
		t.Error(err)
	}
}

// A launch that is refused leaves the definition as it was.
func TestLaunch_RefusedLeavesTheDefinition(t *testing.T) {
	def := songPartsDef + "    song_parts: [drums]\n"
	s, id := partsProject(t, def)
	_, _, lerr := s.Launch(id, RunRequest{Only: "song", GPU: "x"}) // a card that is not a number
	if lerr == nil {
		t.Fatal("the launch was not refused")
	}
	after, _ := s.ProjectDefinition(id)
	if strings.TrimSpace(string(after)) != strings.TrimSpace(def) {
		t.Errorf("the refused launch changed the definition:\n%s", after)
	}
}
