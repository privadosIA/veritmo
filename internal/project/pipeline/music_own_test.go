package pipeline

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/cache"
	"veritmo/internal/project/config"
)

// putOwnSource writes sources/<name> in the project of the environment.
func putOwnSource(t *testing.T, env *musicEnv, name string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(env.dir, config.SourcesSubdir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.dir, config.SourcesSubdir, name), content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func ownSongTrack() config.Track {
	return config.Track{ID: "mia", OwnSong: "mi-cancion.mp3", RightsConfirmed: true, Title: "Mi canción", Lyrics: "uno\ndos", VocalLanguage: "es"}
}

// ffmpegWrites says whether a run asked ffmpeg to write a file (not only to measure): an own song is never re-encoded.
func ffmpegWrites(env *musicEnv) bool {
	for _, c := range env.fr.Calls() {
		if c.Name == "ffmpeg" && !strings.Contains(strings.Join(c.Args, " "), "-f null") {
			return true
		}
	}
	return false
}

func TestOwnSong_TheExportIsTheSourceByteForByteAndTheEntryIsOwn(t *testing.T) {
	env := newMusicEnv(t)
	src := bytes.Repeat([]byte("ID3-own-song-"), 4000)
	putOwnSource(t, env, "mi-cancion.mp3", src)
	cfg := musicConfig(ownSongTrack())
	loud := -14.0
	cfg.Defaults.Music = &config.Music{LoudnessLUFS: &loud} // does not apply to an own song
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(env.dir, "out", "songs", "mia.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, src) {
		t.Fatal("the exported song is not the source, byte for byte")
	}
	if names := engineCalls(env.fr); len(names) != 0 {
		t.Errorf("an own song calls no engine: %v", names)
	}
	if ffmpegWrites(env) {
		t.Error("an own song is never re-encoded, evened or tagged")
	}
	e := readMusicManifest(t, env.dir).Tracks[0]
	sum, _ := cache.FileSHA256(filepath.Join(env.dir, config.SourcesSubdir, "mi-cancion.mp3"))
	if e.Origin != "own" || e.TrackID != "mia" || e.Variant != 0 || e.SHA256 != sum || e.File != "out/songs/mia.mp3" {
		t.Fatalf("entry = %+v", e)
	}
	if e.AudioSeconds != 20 || e.Title != "Mi canción" || e.LyricsRequested != "uno\ndos" || e.VocalLanguage != "es" {
		t.Errorf("entry = %+v", e)
	}
	if e.SynthModel != "" || e.Caption != "" || e.EffectiveSeed != 0 || e.UseLM || e.LoudnessGain != nil || e.LoudnessFrom != nil || e.Cover != "" {
		t.Errorf("an own song names no model, seed, caption or loudness gain: %+v", e)
	}
	if e.Params["own_song"] != "mi-cancion.mp3" {
		t.Errorf("params = %v", e.Params)
	}
	if e.Check == nil {
		t.Error("the usual checks are read")
	}
}

func TestOwnSong_AnInstrumentalEntryHasNoLyricsAndAWavKeepsItsExtension(t *testing.T) {
	env := newMusicEnv(t)
	putOwnSource(t, env, "directo.wav", []byte("RIFF-wav"))
	tr := config.Track{ID: "mia", OwnSong: "directo.wav", RightsConfirmed: true, Instrumental: true, Lyrics: "ignored"}
	if _, _, err := env.run(t, musicConfig(tr), Options{}); err != nil {
		t.Fatal(err)
	}
	e := readMusicManifest(t, env.dir).Tracks[0]
	if e.File != "out/songs/mia.wav" || e.LyricsRequested != "" || !e.Instrumental {
		t.Fatalf("entry = %+v", e)
	}
	if _, err := os.Stat(filepath.Join(env.dir, "out", "songs", "mia.wav")); err != nil {
		t.Fatal(err)
	}
}

func TestOwnSong_RunAgainCopiesNothingAndAReplacedSourceIsCopiedAndChangesTheHash(t *testing.T) {
	env := newMusicEnv(t)
	putOwnSource(t, env, "mi-cancion.mp3", []byte("first content"))
	cfg := musicConfig(ownSongTrack())
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	exported := filepath.Join(env.dir, "out", "songs", "mia.mp3")
	old := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(exported, old, old); err != nil {
		t.Fatal(err)
	}
	first := readMusicManifest(t, env.dir).Tracks[0]

	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(exported); !fi.ModTime().Equal(old) {
		t.Error("an unchanged source is copied again")
	}
	if again := readMusicManifest(t, env.dir).Tracks[0]; again.SHA256 != first.SHA256 || again.File != first.File {
		t.Errorf("the entry changed: %+v / %+v", first, again)
	}

	putOwnSource(t, env, "mi-cancion.mp3", []byte("another content"))
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exported); string(b) != "another content" {
		t.Errorf("the replaced source was not copied: %q", b)
	}
	if third := readMusicManifest(t, env.dir).Tracks[0]; third.SHA256 == first.SHA256 {
		t.Error("the entry keeps the hash of the old song")
	}
}

func TestOwnSong_ARunOfAnotherTrackKeepsItsEntryAndFile(t *testing.T) {
	env := newMusicEnv(t)
	putOwnSource(t, env, "mi-cancion.mp3", []byte("my song"))
	cfg := musicConfig(ownSongTrack(), config.Track{ID: "b", Prompt: "p", Lyrics: "x"})
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := env.run(t, cfg, Options{Only: "b", Force: true}); err != nil {
		t.Fatal(err)
	}
	m := readMusicManifest(t, env.dir)
	if len(m.Tracks) != 2 || m.Tracks[0].TrackID != "mia" || m.Tracks[0].Origin != "own" {
		t.Fatalf("tracks = %+v", m.Tracks)
	}
	if b, err := os.ReadFile(filepath.Join(env.dir, "out", "songs", "mia.mp3")); err != nil || string(b) != "my song" {
		t.Errorf("the own song's file is gone: %v %q", err, b)
	}
}

func TestOwnSong_OnlyOwnSongsStartNoEngineAndNeedNoEngineProgram(t *testing.T) {
	env := newMusicEnv(t)
	putOwnSource(t, env, "mi-cancion.mp3", []byte("my song"))
	cfg := musicConfig(ownSongTrack())
	if runNeedsMusicEngine(cfg, cache.NewOnlyFilter("")) {
		t.Error("only own songs: no engine")
	}
	if got := RequiredBinariesFor(cfg, ""); strings.Join(got, ",") != "ffmpeg,ffprobe" {
		t.Errorf("binaries = %v: no engine program for own songs", got)
	}
	if err := PreflightFor(cfg, "", func(bin string) (string, error) {
		if strings.HasPrefix(bin, "ace-") || strings.HasPrefix(bin, "sd") {
			t.Errorf("preflight looked for %s", bin)
		}
		return "/usr/bin/" + bin, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, evs, err := env.run(t, cfg, Options{}); err != nil || len(engineCalls(env.fr)) != 0 {
		t.Fatalf("err %v, engine calls %v, events %d", err, engineCalls(env.fr), len(evs))
	}

	// a project with a generated track too: the engine is asked for it and only for it, once
	mixed := musicConfig(ownSongTrack(), config.Track{ID: "b", Prompt: "p", Lyrics: "x"})
	if !runNeedsMusicEngine(mixed, cache.NewOnlyFilter("")) || runNeedsMusicEngine(mixed, cache.NewOnlyFilter("mia")) {
		t.Error("a run needs the engine for the generated track, and not when limited to the own one")
	}
	if got := RequiredBinariesFor(mixed, ""); !strings.Contains(strings.Join(got, ","), "ace-synth") {
		t.Errorf("a generated track needs its program: %v", got)
	}
	env2 := newMusicEnv(t)
	putOwnSource(t, env2, "mi-cancion.mp3", []byte("my song"))
	if _, _, err := env2.run(t, mixed, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(engineCalls(env2.fr), ","); got != "ace-synth" {
		t.Errorf("engine calls = %s, want one synth for the generated track", got)
	}
}

func TestOwnSong_AMissingSourceFailsTheRunNamingIt(t *testing.T) {
	env := newMusicEnv(t)
	_, _, err := env.run(t, musicConfig(ownSongTrack()), Options{})
	if err == nil || !strings.Contains(err.Error(), "mi-cancion.mp3") {
		t.Fatalf("err = %v", err)
	}
}
