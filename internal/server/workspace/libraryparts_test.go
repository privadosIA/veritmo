package workspace

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/music/music"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// songWithParts makes a music project with a song and its separated drums, both in the library.
func songWithParts(t *testing.T, s *testServer, id string) {
	t.Helper()
	createProject(t, s, id)
	y := "project: " + id + "\noutput:\n  mode: music\ntracks:\n  - {id: ballad, prompt: p}\n" +
		"  - {id: ballad-drums, prompt: d, task: separate, source: \"song:ballad\", stem: drums, part_of: ballad}\n"
	if err := s.SaveProjectDefinition(id, []byte(y), "save"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(s.ProjectDir(id), "out", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	m := export.MusicManifest{Project: id, Mode: "music", GeneratedAt: "2026-10-13T10:00:00Z"}
	for i, track := range []string{"ballad", "ballad-drums"} {
		file := filepath.Join("out", id, track+".mp3")
		if err := os.WriteFile(filepath.Join(s.ProjectDir(id), file), []byte("mp3"), 0o644); err != nil {
			t.Fatal(err)
		}
		e := export.MusicEntry{TrackID: track, EffectiveSeed: int64(5 + i), Title: track, File: file, AudioSeconds: 60}
		if track == "ballad" {
			e.SynthModel = music.HeartMulaSynthModel
		}
		m.Tracks = append(m.Tracks, e)
	}
	if err := export.WriteMusicManifest(filepath.Join(dir, "manifest.json"), m); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SyncLibrary(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}

// A separated part says of which song it is, everywhere a song is answered, and the list can leave the parts out with its pages and total right.
func TestLibrarySongs_APartSaysOfWhichSongAndCanBeLeftOut(t *testing.T) {
	s, _ := newProjectsServer(t)
	songWithParts(t, s, "demo")
	songProject(t, s, "other", "", [2]any{"d", int64(1)})

	check := func(where string, songs []librarySong) {
		t.Helper()
		for _, song := range songs {
			part := song.TrackID == "ballad-drums"
			if part && (song.PartOf != "ballad" || song.Stem != "drums") || !part && (song.PartOf != "" || song.Stem != "") {
				t.Errorf("%s: %s part_of %q stem %q", where, song.Key, song.PartOf, song.Stem)
			}
		}
	}
	all, _ := getSongs(t, s, "")
	if len(all) != 3 {
		t.Fatalf("without the filter everything is there: %s", keysOf(all))
	}
	var listed []librarySong
	for _, v := range all {
		listed = append(listed, v.librarySong)
	}
	check("the list", listed)
	check("the library", getLibrary(t, s).Songs)
	one := decode[songView](t, doJSON(t, s.Handler(), http.MethodGet, "/api/library/songs/demo%2Fballad-drums%2F6", nil))
	rated := decode[songView](t, rateSong(t, s, "demo/ballad-drums/6", map[string]int{"stars": 3}))
	check("one and rated", []librarySong{one.librarySong, rated.librarySong})
	if one.PartOf != "ballad" || rated.PartOf != "ballad" {
		t.Errorf("one: %q rated: %q", one.PartOf, rated.PartOf)
	}

	without, rec := getSongs(t, s, "?parts=false&limit=1&sort=title")
	if len(without) != 1 || without[0].PartOf != "" || rec.Header().Get("X-Total-Count") != "2" {
		t.Fatalf("parts=false: %s, total %q", keysOf(without), rec.Header().Get("X-Total-Count"))
	}
	if with, _ := getSongs(t, s, "?parts=true"); len(with) != 3 {
		t.Fatalf("parts=true: %s", keysOf(with))
	}
	tracks, rec := getTracks(t, s, "&parts=false&limit=5")
	if got := tracksOf(tracks); len(tracks) != 2 || rec.Header().Get("X-Total-Count") != "2" {
		t.Fatalf("by track: %s, total %q", got, rec.Header().Get("X-Total-Count"))
	}
	if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/library/songs?parts=no", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("parts=no: %d", rec.Code)
	}
}

// A part cut out of a song says what made the song, and one indexed before is put right without touching anything else.
func TestLibrarySongs_ASeparatedPartSaysItsSongsGenerator(t *testing.T) {
	s, _ := newProjectsServer(t)
	songWithParts(t, s, "demo")
	check := func(when string) {
		t.Helper()
		all, _ := getSongs(t, s, "")
		if len(all) != 2 {
			t.Fatalf("%s: %s", when, keysOf(all))
		}
		for _, song := range all {
			if song.Generator != config.GeneratorHeartMuLa {
				t.Errorf("%s: %s says %q", when, song.TrackID, song.Generator)
			}
		}
		if byGenerator, _ := getSongs(t, s, "?generator=heartmula"); len(byGenerator) != 2 {
			t.Errorf("%s: by generator: %s", when, keysOf(byGenerator))
		}
	}
	check("indexed now")
	var rows []SongRow
	if err := s.songs.db.DB.Where("track_id = ?", "ballad-drums").Find(&rows).Error; err != nil || len(rows) != 1 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	rows[0].Model, rows[0].Doc.V.Generator = config.GeneratorACEStep, config.GeneratorACEStep
	if err := s.songs.db.DB.Save(&rows[0]).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.FixPartGenerators(); err != nil {
		t.Fatal(err)
	}
	check("put right")
}
