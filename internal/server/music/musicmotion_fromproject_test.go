package music

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/music/clipproject"
	"veritmo/internal/music/musicmotion"
	"veritmo/internal/project/config"
)

// videoclipOf makes the project of a chopped song with every piece generated (the files of the engine are stubs) and returns the scenes it has.
func videoclipOf(t *testing.T, s *testServer, id string) []config.Scene {
	t.Helper()
	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll(filepath.Join(root, "models", "video"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := songProjectBase
	for _, f := range []string{"diffusion_model", "llm", "vae", "audio_vae", "connectors"} {
		rel := filepath.Join("models", "video", f+".bin")
		if err := os.WriteFile(filepath.Join(root, rel), []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
		yaml = strings.Replace(yaml, "    frames: 121\n", "    frames: 121\n    "+f+": "+rel+"\n", 1)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", map[string]any{"id": id, "yaml": yaml})
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var made songProjectOut
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	// the shots are shown and kept in the project's sources, to be found later
	raw, err := os.ReadFile(filepath.Join(s.ws.ProjectDir(id), "sources", clipproject.ShotsFile))
	var kept []clipproject.Shot
	if err != nil || json.Unmarshal(raw, &kept) != nil || len(kept) == 0 || len(kept) != len(made.Shots) || kept[0].Scene == "" || kept[len(kept)-1].End < 19.99 {
		t.Fatalf("shots.json: %v %s", err, raw)
	}
	cfg, err := s.ws.ProjectConfig(id)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Scenes
}

func TestTheClipsOfAVideoclipProjectFillTheVideoTrackOfAPieceOfTheSameSong(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	fakeProbe(t)
	s := mmServer(t)
	chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	scenes := videoclipOf(t, s, "clip")
	v := newPiece(t, s, nil)
	base := "/api/music-motion/pieces/" + v.ID
	// the typography is drawn over the clips: the pieces of the text are parts that go over video
	plain := trackScript(v)
	for i, p := range plain.Pieces {
		p.Part, p.Params, p.Animate, p.With, p.Mode, p.Hit = "blank", nil, nil, nil, "", nil
		plain.Pieces[i] = p
	}
	saveScript(t, s, base, plain)
	// four pieces of five seconds, one clip each at least
	var generated int
	for _, sc := range scenes {
		if sc.Animate {
			generated++
		}
	}
	if generated < 4 {
		t.Fatalf("%d animated scenes in %+v", generated, scenes)
	}

	// before the clips are made nothing is copied and the track is untouched
	rec := doJSON(t, s.Handler(), http.MethodPost, base+"/video/from-project", map[string]any{"project": "clip"})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "not made yet") {
		t.Fatalf("clips not made: %d %s", rec.Code, rec.Body)
	}
	if got := pieceOf(t, s, v.ID); len(got.Script.Video) != 0 {
		t.Fatalf("the track changed: %+v", got.Script.Video)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/video/from-project", map[string]any{"project": "nobody"}); rec.Code != http.StatusNotFound {
		t.Errorf("unknown project: %d", rec.Code)
	}

	// the project is rendered: each animated scene has its clip, as long as the scene
	for _, sc := range scenes {
		if !sc.Animate {
			continue
		}
		path := filepath.Join(s.ws.ProjectDir("clip"), "cache", "scene_"+sc.ID+".mp4")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, fakeVideo(*sc.SilenceSeconds), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rec = doJSON(t, s.Handler(), http.MethodPost, base+"/video/from-project", map[string]any{"project": "clip"})
	var script musicmotion.Script
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &script) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if len(script.Video) != generated {
		t.Fatalf("%d items for %d clips: %+v", len(script.Video), generated, script.Video)
	}
	for i, it := range script.Video {
		if it.Clip != "clip-"+it.ID+".mp4" || it.End <= it.Start {
			t.Errorf("item %d: %+v", i, it)
		}
		if i > 0 && it.Start < script.Video[i-1].End-1e-9 {
			t.Errorf("items %d and %d overlap: %+v %+v", i-1, i, script.Video[i-1], it)
		}
		if _, err := os.Stat(filepath.Join(s.mHandler.pieceSources(v.ID), it.Clip)); err != nil {
			t.Errorf("the clip of %s is not kept in the piece: %v", it.ID, err)
		}
	}
	if first, last := script.Video[0], script.Video[len(script.Video)-1]; first.Start != 0 || last.End < 19.99 || last.End > 20.01 {
		t.Errorf("the track covers the song: %v to %v", first.Start, last.End)
	}
	if got := pieceOf(t, s, v.ID); len(got.Script.Video) != generated {
		t.Errorf("it is saved: %d", len(got.Script.Video))
	}

	// again: the same items, not twice; and a track of the person's own survives unless `replace` is asked
	rec = doJSON(t, s.Handler(), http.MethodPost, base+"/video/from-project", map[string]any{"project": "clip"})
	var again musicmotion.Script
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &again) != nil || len(again.Video) != generated {
		t.Fatalf("repeated: %d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, s.Handler(), http.MethodPost, base+"/video/from-project", map[string]any{"project": "clip", "replace": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("replace: %d %s", rec.Code, rec.Body)
	}

	// a project made from another cut of the song does not fit
	chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 4})
	rec = doJSON(t, s.Handler(), http.MethodPost, base+"/video/from-project", map[string]any{"project": "clip"})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("another cut: %d %s", rec.Code, rec.Body)
	}
}
