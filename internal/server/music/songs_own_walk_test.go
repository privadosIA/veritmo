package music

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/music/director"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// makeNightDriveOwn turns the exported song of mmServer (night_drive) into the entry an own song has: no synthesis model, seed or caption, and its lyrics
// only as the track asked for them (an own song has no "sung" lyrics: nothing sang them).
func makeNightDriveOwn(t *testing.T, s *testServer) export.MusicEntry {
	t.Helper()
	path := filepath.Join(s.ws.ProjectDir("songs"), "out", "songs", "manifest.json")
	m, err := export.ReadMusicManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range m.Tracks {
		e := &m.Tracks[i]
		if e.TrackID != "night_drive" {
			continue
		}
		e.Origin, e.SynthModel, e.Caption, e.EffectiveSeed, e.UseLM = "own", "", "", 0, false
		e.LyricsRequested, e.LyricsSung = e.LyricsSung, ""
		e.Params = map[string]any{"own_song": "night-drive.mp3"}
	}
	if err := export.WriteMusicManifest(path, m); err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Tracks {
		if e.TrackID == "night_drive" {
			return e
		}
	}
	t.Fatal("no night_drive")
	return export.MusicEntry{}
}

// Every route that takes a song of a project finds an own one as {track}/0, and none of them asks it for a field of a generation (a caption, a seed, a model):
// the song is chopped, the director writes for it, the video project is made with the song as the master of its sound, the plan of a videoclip is made and
// a piece of music motion is made from it.
func TestOwnSong_EveryRouteThatTakesASongFindsIt(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	own := makeNightDriveOwn(t, s)
	s.directorSeam = func(context.Context, string) (director.Chatter, error) { return &scriptedDirector{version: 1}, nil }
	post := func(path string, body any) (int, []byte) {
		rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+path, body)
		return rec.Code, rec.Body.Bytes()
	}

	// chop: the pieces come from the copied file
	chopped := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	n := len(chopped.Manifest.Pieces)
	if n < 2 {
		t.Fatalf("%d pieces", n)
	}
	// direction: a treatment and the prompts of every piece, with no style from a caption
	code, raw := post("/treatment", map[string]any{"idea": "a driver"})
	if code != http.StatusOK {
		t.Fatalf("treatment: %d %s", code, raw)
	}
	var d directionResponse
	_ = json.Unmarshal(raw, &d)
	tr := *d.Direction.Treatment
	tr.Approved = true
	if rec := doJSON(t, s.Handler(), http.MethodPut, chopPath+"/treatment", tr); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	if code, raw = post("/prompts", map[string]any{}); code != http.StatusOK {
		t.Fatalf("prompts: %d %s", code, raw)
	}
	// the video project, with the song as the master of its sound
	pictures := map[string]any{}
	for i := 1; i <= n; i++ {
		pictures[strconv.Itoa(i)] = map[string]any{"kind": "picture"}
	}
	noEngine := strings.Replace(songProjectBase, "  animate:\n    engine: ltx-2.3\n    frames: 121\n", "", 1)
	if code, raw = post("/project", map[string]any{"id": "clip", "yaml": noEngine, "lyrics": "subtitle", "pieces": pictures}); code != http.StatusCreated {
		t.Fatalf("project: %d %s", code, raw)
	}
	var out songProjectOut
	_ = json.Unmarshal(raw, &out)
	cfg, err := config.LoadBytes([]byte(out.YAML))
	if err != nil || cfg.BGM == nil || !cfg.BGM.SongMaster {
		t.Fatalf("the song is not the master of the sound (%v):\n%s", err, out.YAML)
	}
	copied, err := os.ReadFile(filepath.Join(s.ws.ProjectDir("clip"), "sources", "song.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	original, _ := os.ReadFile(filepath.Join(s.ws.ProjectDir("songs"), own.File))
	if string(copied) != string(original) {
		t.Error("the song of the video project is not the own song, byte for byte")
	}
	// the plan of a videoclip (no model: the estimate from the lyrics)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/songs/videoclip/plan", map[string]any{"track_id": "night_drive", "variant": 0})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "night_drive.mp3") {
		t.Errorf("plan: %d %s", rec.Code, rec.Body)
	}
	// the video project says the song is the person's own, so that the recipe of its video can name it
	if cfg.OwnSong != own.Title {
		t.Errorf("own_song of the videoclip project = %q, want %q", cfg.OwnSong, own.Title)
	}
	// a piece of music motion is made from it, and the project it is rendered as says the same
	v := newPiece(t, s, nil)
	if v.ID == "" {
		t.Fatal("no piece")
	}
	rec = doJSON(t, s.Handler(), http.MethodPost, "/api/music-motion/pieces/"+v.ID+"/render", nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("render: %d %s", rec.Code, rec.Body)
	}
	yml, err := os.ReadFile(filepath.Join(s.pieceDir(v.ID), "scenes.yaml"))
	if err != nil || !strings.Contains(string(yml), `own_song: "`+own.Title+`"`) {
		t.Errorf("the project of the piece (%v):\n%s", err, yml)
	}
}

// A piece made on a generated song says nothing about an own one.
func TestOwnSong_AGeneratedSongsPieceCarriesNoOwnSong(t *testing.T) {
	s := mmServer(t)
	v := newPiece(t, s, nil)
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music-motion/pieces/"+v.ID+"/render", nil); rec.Code != http.StatusAccepted {
		t.Fatalf("render: %d %s", rec.Code, rec.Body)
	}
	if yml, _ := os.ReadFile(filepath.Join(s.pieceDir(v.ID), "scenes.yaml")); strings.Contains(string(yml), "own_song") {
		t.Errorf("a generated song is named as an own one:\n%s", yml)
	}
}
