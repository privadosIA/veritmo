package config

import (
	"os"
	"path/filepath"
	"testing"
)

// ownProject returns a project directory holding sources/mi-cancion.mp3 and sources/directo.wav.
func ownProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, SourcesSubdir), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"mi-cancion.mp3", "directo.wav", "suelta.flac"} {
		if err := os.WriteFile(filepath.Join(dir, SourcesSubdir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func ownTrack() Track {
	return Track{ID: "mia", OwnSong: "mi-cancion.mp3", RightsConfirmed: true}
}

func TestOwnSong_AValidTrackNeedsNoPromptAndMayCarryItsOwnFields(t *testing.T) {
	dir := ownProject(t)
	bpm := 120
	for name, tr := range map[string]Track{
		"minimal":      ownTrack(),
		"wav":          {ID: "mia", OwnSong: "directo.wav", RightsConfirmed: true},
		"complete":     {ID: "mia", OwnSong: "mi-cancion.mp3", RightsConfirmed: true, Title: "Mi canción", Lyrics: "uno\ndos", VocalLanguage: "es", BPM: &bpm, KeyScale: "A minor", TimeSignature: "4"},
		"instrumental": {ID: "mia", OwnSong: "mi-cancion.mp3", RightsConfirmed: true, Instrumental: true},
		"one variant":  {ID: "mia", OwnSong: "mi-cancion.mp3", RightsConfirmed: true, Variants: func() *int { v := 1; return &v }()},
	} {
		c := musicCfg(tr)
		if err := c.ValidateInDir(linked(dir)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if !c.Tracks[0].IsOwn() {
			t.Errorf("%s: not an own song", name)
		}
	}
}

func TestOwnSong_Refusals(t *testing.T) {
	dir := ownProject(t)
	one, two := 1, 2
	seed := 7
	use := false
	scale := 0.5
	dur := 30.0
	with := func(f func(*Track)) Track {
		tr := ownTrack()
		f(&tr)
		return tr
	}
	cases := map[string]struct {
		tr   Track
		want string
	}{
		"no confirmation":  {with(func(t *Track) { t.RightsConfirmed = false }), "rights_confirmed: true"},
		"missing source":   {with(func(t *Track) { t.OwnSong = "nada.mp3" }), `own_song "nada.mp3" not found`},
		"flac":             {with(func(t *Track) { t.OwnSong = "suelta.flac" }), "convert it to MP3 or WAV"},
		"m4a":              {with(func(t *Track) { t.OwnSong = "x.m4a" }), "convert it to MP3 or WAV"},
		"ogg":              {with(func(t *Track) { t.OwnSong = "x.ogg" }), "convert it to MP3 or WAV"},
		"opus":             {with(func(t *Track) { t.OwnSong = "x.opus" }), "convert it to MP3 or WAV"},
		"other extension":  {with(func(t *Track) { t.OwnSong = "x.txt" }), "must be an .mp3 or .wav"},
		"a path":           {with(func(t *Track) { t.OwnSong = "../mi-cancion.mp3" }), "not a path"},
		"a folder":         {with(func(t *Track) { t.OwnSong = "a/mi-cancion.mp3" }), "not a path"},
		"prompt":           {with(func(t *Track) { t.Prompt = "jazz" }), "prompt belongs to a generation"},
		"tags":             {with(func(t *Track) { t.Tags = "piano" }), "tags belongs to a generation"},
		"task":             {with(func(t *Track) { t.Task = TaskCover }), "task belongs to a generation"},
		"source":           {with(func(t *Track) { t.Source = "mi-cancion.mp3" }), "source belongs to a generation"},
		"reference":        {with(func(t *Track) { t.Reference = "mi-cancion.mp3" }), "reference belongs to a generation"},
		"adapter":          {with(func(t *Track) { t.Adapter = "x" }), "adapter belongs to a generation"},
		"adapter_scale":    {with(func(t *Track) { t.AdapterScale = &scale }), "adapter_scale belongs to a generation"},
		"seed":             {with(func(t *Track) { t.Seed = &seed }), "seed belongs to a generation"},
		"variants":         {with(func(t *Track) { t.Variants = &two }), "variants belongs to a generation"},
		"use_lm":           {with(func(t *Track) { t.UseLM = &use }), "use_lm belongs to a generation"},
		"duration_seconds": {with(func(t *Track) { t.DurationSeconds = &dur }), "duration_seconds belongs to a generation"},
		"cover":            {with(func(t *Track) { t.Cover = CoverOff }), "cover belongs to a generation"},
		"vocals":           {with(func(t *Track) { t.Vocals = "female" }), "vocals belongs to a generation"},
	}
	_ = one
	for name, tc := range cases {
		err := musicCfg(tc.tr).ValidateInDir(linked(dir))
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		wantErr(t, err, tc.want)
	}
}

func TestOwnSong_AProjectOfOwnSongsNeedsNoMusicEngineOrModels(t *testing.T) {
	dir := ownProject(t)
	c := &Config{Project: "songs", Output: Output{Mode: ModeMusic}, Tracks: []Track{ownTrack()}, Defaults: Defaults{Music: &Music{ModelsDir: "models-that-are-not-there"}}}
	if err := c.ValidateInDir(linked(dir)); err != nil {
		t.Fatalf("only own songs, no models: %v", err)
	}
	if c.GeneratesMusic() || c.UsesLM() {
		t.Error("an own song is neither generated nor composed")
	}
	// a generated track next to it brings the models back
	c.Tracks = append(c.Tracks, Track{ID: "otra", Prompt: "jazz"})
	if err := c.ValidateInDir(linked(dir)); err == nil {
		t.Error("a generated track still needs the models")
	}
	if !c.GeneratesMusic() {
		t.Error("a project with a generated track generates")
	}
}

func TestOwnSong_ItsExportNameKeepsTheExtensionOfItsSource(t *testing.T) {
	dir := ownProject(t)
	// the generated track "mia" with the default format (mp3) and the own song "mia" as wav would both export mia.*: only the same extension collides
	own := Track{ID: "mia", OwnSong: "directo.wav", RightsConfirmed: true}
	c := musicCfg(own, Track{ID: "mia2", Prompt: "jazz"})
	if err := c.ValidateInDir(linked(dir)); err != nil {
		t.Fatalf("different names: %v", err)
	}
	c = musicCfg(Track{ID: "mia", OwnSong: "directo.wav", RightsConfirmed: true}, Track{ID: "mia", OwnSong: "mi-cancion.mp3", RightsConfirmed: true})
	wantErr(t, c.ValidateInDir(linked(dir)), "duplicate track id")
}

func TestOwnSong_RoundTripsThroughYAML(t *testing.T) {
	dir := ownProject(t)
	y := "project: songs\noutput:\n  mode: music\ntracks:\n  - id: mia\n    own_song: mi-cancion.mp3\n    title: Mi canción\n    lyrics: |\n      uno\n      dos\n    rights_confirmed: true\n    rights_confirmed_at: \"2026-12-12T10:00:00Z\"\n    rights_client: dashboard\n"
	path := filepath.Join(dir, "scenes.yaml")
	if err := os.WriteFile(path, []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	tr := c.Tracks[0]
	if tr.OwnSong != "mi-cancion.mp3" || !tr.RightsConfirmed || tr.RightsConfirmedAt != "2026-12-12T10:00:00Z" || tr.RightsClient != "dashboard" {
		t.Errorf("track = %+v", tr)
	}
}

// An own song may name the video its audio was taken from (change add-own-video-lyrics); the video must be one of sources/.
func TestOwnSong_TheVideoItWasTakenFrom(t *testing.T) {
	dir := ownProject(t)
	if err := os.WriteFile(filepath.Join(dir, SourcesSubdir, "mi-video.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	with := func(video string) Track {
		tr := ownTrack()
		tr.OwnVideo = video
		return tr
	}
	if err := musicCfg(with("mi-video.mp4")).ValidateInDir(linked(dir)); err != nil {
		t.Errorf("a kept video: %v", err)
	}
	for name, tc := range map[string]struct{ video, want string }{
		"missing":    {"nada.mp4", `own_video "nada.mp4" not found`},
		"a path":     {"../mi-video.mp4", "not a path"},
		"not a clip": {"mi-cancion.mp3", "must be the name of a .mp4"},
	} {
		err := musicCfg(with(tc.video)).ValidateInDir(linked(dir))
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		wantErr(t, err, tc.want)
	}
	// a video without the song it was taken from is not a track of anything
	tr := Track{ID: "x", Prompt: "jazz", OwnVideo: "mi-video.mp4"}
	wantErr(t, musicCfg(tr).ValidateInDir(linked(dir)), "own_video belongs to an own song")
}
