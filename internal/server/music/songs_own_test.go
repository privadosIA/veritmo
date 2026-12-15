package music

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// ownServer is a server whose runs find every program and whose ffprobe and ffmpeg answer like the real ones, with a music project "songs" that has one
// generated track and, when withSource is true, an MP3 uploaded to its sources.
func ownServer(t *testing.T, withSource bool) *testServer {
	t.Helper()
	s, _ := newProjectsServer(t)
	installMusicModels(t)
	s.Look = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		switch inv.Name {
		case "ffprobe":
			return runner.ScriptedResult{Stdout: []byte(`{"format":{"duration":"31.500000"}}`)}
		case "ffmpeg":
			if strings.Contains(strings.Join(inv.Args, " "), "astats") {
				return runner.ScriptedResult{Stdout: []byte("lavfi.astats.Overall.Peak_level=-3.0\n")}
			}
		}
		return runner.ScriptedResult{}
	})
	s.MediaRunner = fr
	createProject(t, s, "songs")
	if rec := putConfig(t, s, "songs", musicYAML); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if withSource {
		if rec := putSource(t, s, "songs", "mi-cancion.mp3", []byte("ID3 my own song")); rec.Code != http.StatusCreated {
			t.Fatalf("upload: %d %s", rec.Code, rec.Body)
		}
	}
	return s
}

func ownBody(extra map[string]any) map[string]any {
	b := map[string]any{"source": "mi-cancion.mp3", "title": "Mi canción", "lyrics": "uno\ndos", "vocal_language": "es", "rights_confirmed": true, "client": "dashboard"}
	for k, v := range extra {
		if v == nil {
			delete(b, k)
		} else {
			b[k] = v
		}
	}
	return b
}

func waitRunEnds(t *testing.T, s *testServer, runID string) string {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/runs/"+runID, nil)
		var r struct {
			Run struct {
				State string `json:"state"`
			} `json:"run"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		if r.Run.State == "succeeded" || r.Run.State == "failed" {
			if r.Run.State == "failed" {
				t.Fatalf("the run failed: %s", rec.Body)
			}
			return r.Run.State
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the run did not end: %s", doJSON(t, s.Handler(), http.MethodGet, "/api/runs/"+runID, nil).Body)
	return ""
}

func definitionOf(t *testing.T, s *testServer, id string) string {
	t.Helper()
	b, err := s.Workspace.ProjectDefinition(id)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOwnSongRoute_AddsTheTrackWithItsRightsAndTheRunCopiesTheSong(t *testing.T) {
	s := ownServer(t, true)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/songs/songs/own", ownBody(nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var ans OwnSongAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if ans.TrackID != "mi-cancion" || ans.Variant != 0 || ans.RunID == "" {
		t.Fatalf("answer = %+v", ans)
	}
	def := definitionOf(t, s, "songs")
	for _, frag := range []string{"own_song: mi-cancion.mp3", "rights_confirmed: true", "rights_confirmed_at:", "rights_client: dashboard", "title: Mi canción", "id: ballad"} {
		if !strings.Contains(def, frag) {
			t.Errorf("the definition lacks %q:\n%s", frag, def)
		}
	}
	cfg, err := config.LoadBytes([]byte(def))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Tracks) != 3 || !cfg.Tracks[2].IsOwn() || cfg.Tracks[2].RightsConfirmedAt == "" {
		t.Fatalf("tracks = %+v", cfg.Tracks)
	}
	waitRunEnds(t, s, ans.RunID)
	m, err := export.ReadMusicManifest(filepath.Join(s.Workspace.ProjectDir("songs"), "out", "songs", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var own *export.MusicEntry
	for i := range m.Tracks {
		if m.Tracks[i].TrackID == "mi-cancion" {
			own = &m.Tracks[i]
		}
	}
	if own == nil || own.Origin != "own" || own.Variant != 0 || own.AudioSeconds <= 0 || own.SHA256 == "" {
		t.Fatalf("manifest = %+v", m.Tracks)
	}
	if b, _ := os.ReadFile(filepath.Join(s.Workspace.ProjectDir("songs"), own.File)); string(b) != "ID3 my own song" {
		t.Errorf("the exported file is not the upload: %q", b)
	}
}

func TestOwnSongRoute_NeedsTheRightsConfirmedAsTheValueTrueAndWritesNothingOtherwise(t *testing.T) {
	s := ownServer(t, true)
	before := definitionOf(t, s, "songs")
	for name, v := range map[string]any{"missing": nil, "false": false, "text": "true", "number": 1} {
		rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/songs/songs/own", ownBody(map[string]any{"rights_confirmed": v}))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), ReasonRightsConfirmationRequired) {
			t.Errorf("%s: status %d: %s", name, rec.Code, rec.Body)
		}
	}
	if definitionOf(t, s, "songs") != before {
		t.Error("a refused request wrote the definition")
	}
	if runs, _ := s.Workspace.RunsOf("songs"); len(runs) != 0 {
		t.Errorf("a refused request started a run: %d", len(runs))
	}
}

func TestOwnSongRoute_RefusesWhatIsNotAnMP3OrWavInTheSourcesOrNotAMusicProject(t *testing.T) {
	s := ownServer(t, true)
	if rec := putSource(t, s, "songs", "x.png", []byte("\x89PNG\r\n\x1a\n")); rec.Code != http.StatusCreated {
		t.Logf("picture upload: %d", rec.Code)
	}
	before := definitionOf(t, s, "songs")
	cases := map[string]struct {
		body map[string]any
		want string
	}{
		"missing":   {ownBody(map[string]any{"source": "nada.mp3"}), "not in the project's sources"},
		"none":      {ownBody(map[string]any{"source": nil}), "source is needed"},
		"flac":      {ownBody(map[string]any{"source": "disco.flac"}), config.OwnSongFormatHint},
		"m4a":       {ownBody(map[string]any{"source": "disco.m4a"}), config.OwnSongFormatHint},
		"a path":    {ownBody(map[string]any{"source": "../x.mp3"}), "not a path"},
		"a picture": {ownBody(map[string]any{"source": "x.png"}), "an .mp3 or .wav"},
		"bad id":    {ownBody(map[string]any{"track_id": "no good"}), "track_id"},
	}
	for name, tc := range cases {
		rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/songs/songs/own", tc.body)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s: status %d: %s", name, rec.Code, rec.Body)
		}
	}
	if definitionOf(t, s, "songs") != before {
		t.Error("a refused request wrote the definition")
	}
	// a project that is not a music one
	createProject(t, s, "clip")
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/clip/songs/own", ownBody(nil))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "not a music project") {
		t.Errorf("a video project: status %d: %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/nope/songs/own", ownBody(nil)); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown project: status %d", rec.Code)
	}
}

func TestOwnSongRoute_AnIdInUseIsAConflictAndAnIdFromTheTitleIsMadeUnique(t *testing.T) {
	s := ownServer(t, true)
	before := definitionOf(t, s, "songs")
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/songs/songs/own", ownBody(map[string]any{"track_id": "ballad"}))
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if definitionOf(t, s, "songs") != before {
		t.Error("the conflict changed the definition")
	}
	// the first song takes the id of its title, the second (same title) gets another one
	first := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/songs/songs/own", ownBody(nil))
	if first.Code != http.StatusAccepted {
		t.Fatalf("first: %d %s", first.Code, first.Body)
	}
	var a OwnSongAnswer
	_ = json.Unmarshal(first.Body.Bytes(), &a)
	waitRunEnds(t, s, a.RunID)
	second := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/songs/songs/own", ownBody(nil))
	if second.Code != http.StatusAccepted {
		t.Fatalf("second: %d %s", second.Code, second.Body)
	}
	var b OwnSongAnswer
	_ = json.Unmarshal(second.Body.Bytes(), &b)
	waitRunEnds(t, s, b.RunID)
	if a.TrackID != "mi-cancion" || b.TrackID != "mi-cancion-2" {
		t.Errorf("ids = %q, %q", a.TrackID, b.TrackID)
	}
}

func TestOwnSongRoute_ABusyProjectIsAConflict(t *testing.T) {
	s := ownServer(t, true)
	release := s.Workspace.SimulateProjectRun("songs")
	defer release()
	before := definitionOf(t, s, "songs")
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/songs/songs/own", ownBody(nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if definitionOf(t, s, "songs") != before {
		t.Error("the conflict changed the definition")
	}
}

func TestOwnSongRoute_AProjectOfOwnSongsIsSavedAndRunWithoutModelsOrAnEngineProgram(t *testing.T) {
	s, _ := newProjectsServer(t)                 // no music models installed
	s.Look = func(name string) (string, error) { // only ffmpeg and ffprobe: no ace-synth, no ace-lm
		if name == "ffmpeg" || name == "ffprobe" {
			return "/usr/bin/" + name, nil
		}
		return "", os.ErrNotExist
	}
	createProject(t, s, "mine")
	if rec := putSource(t, s, "mine", "mi-cancion.mp3", []byte("ID3 mine")); rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	y := "project: mine\noutput: {mode: music}\ntracks:\n  - id: mia\n    own_song: mi-cancion.mp3\n    rights_confirmed: true\n"
	if rec := putConfig(t, s, "mine", y); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/mine/runs", map[string]any{})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("launch: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Run struct {
			ID string `json:"id"`
		} `json:"run"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	waitRunEnds(t, s, out.Run.ID)
	if _, err := os.Stat(filepath.Join(s.Workspace.ProjectDir("mine"), "out", "mine", "mia.mp3")); err != nil {
		t.Fatal(err)
	}
	// a generated track in the same project brings the need back
	y += "  - id: gen\n    prompt: jazz\n"
	if rec := putConfig(t, s, "mine", y); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a generated track without models: status %d: %s", rec.Code, rec.Body)
	}
}

func TestOwnSongRoute_TheLibraryListsItAsOwnWithNoEngine(t *testing.T) {
	s := ownServer(t, true)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/songs/songs/own", ownBody(nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var ans OwnSongAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &ans)
	waitRunEnds(t, s, ans.RunID)
	raw := doJSON(t, s.Handler(), http.MethodGet, "/api/library", nil).Body.String()
	var lib struct {
		Songs []map[string]any `json:"songs"`
	}
	if err := json.Unmarshal([]byte(raw), &lib); err != nil {
		t.Fatal(err)
	}
	var found map[string]any
	for _, sg := range lib.Songs {
		if sg["track_id"] == "mi-cancion" {
			found = sg
		}
	}
	if found == nil {
		t.Fatalf("the song is not in the library: %s", raw)
	}
	if found["origin"] != "own" || found["generator"] != "" || found["title"] != "Mi canción" || found["variant"] != float64(0) || found["lyrics"] != "uno\ndos" {
		t.Errorf("song = %v", found)
	}
	one := doJSON(t, s.Handler(), http.MethodGet, "/api/library/songs/"+strings.ReplaceAll(found["key"].(string), "/", "%2F"), nil)
	if one.Code != http.StatusOK || !strings.Contains(one.Body.String(), `"origin":"own"`) {
		t.Errorf("the song alone: %d %s", one.Code, one.Body)
	}
}
