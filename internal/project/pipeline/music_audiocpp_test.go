package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

// audioCppProject is a music project of one audio.cpp generator, with the model files of its folder in the project's models directory.
func audioCppProject(t *testing.T, env *musicEnv, generator string, files []string, tracks ...config.Track) *config.Config {
	t.Helper()
	for _, f := range files {
		p := filepath.Join(env.dir, "models", "music", generator, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("stub-model"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := musicConfig(tracks...)
	c.Defaults.Music = &config.Music{Generator: generator}
	return c
}

func audioCppCalls(env *musicEnv) (n int) {
	for _, c := range env.fr.Calls() {
		if c.Name == "audiocpp_cli" {
			n++
		}
	}
	return n
}

func TestAudioCpp_ACEMusicMakesTheSongWithoutACEStepAndItGoesThroughTheUsualExport(t *testing.T) {
	env := newMusicEnv(t)
	d := 45.0
	cfg := audioCppProject(t, env, config.GeneratorACEMusic, []string{"ace-music-v1-flash-q8_0.gguf"},
		config.Track{ID: "boda", Prompt: "warm wedding song", Lyrics: "[Verse]\nin the evening light", DurationSeconds: &d})
	out, _, err := env.run(t, cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := engineCalls(env.fr); len(got) != 0 {
		t.Errorf("no ACE-Step program runs: %v", got)
	}
	if audioCppCalls(env) != 1 {
		t.Errorf("one audio.cpp call per song: %d", audioCppCalls(env))
	}
	m := readMusicManifest(t, env.dir)
	if len(m.Tracks) != 1 {
		t.Fatalf("songs: %+v (%s)", m.Tracks, out)
	}
	s := m.Tracks[0]
	if s.SynthModel != "ace-music/ace-music-v1-flash-q8_0.gguf" || s.LMModel != "" || s.UseLM || s.Score != "" {
		t.Errorf("the song records the file that made it: %+v", s)
	}
	if _, err := os.Stat(filepath.Join(env.dir, s.File)); err != nil {
		t.Errorf("the mp3 is exported: %v", err)
	}
	for _, c := range env.fr.Calls() {
		if c.Name == "audiocpp_cli" && (!strings.Contains(strings.Join(c.Args, " "), "--family ace_music") || !strings.Contains(strings.Join(c.Args, " "), "duration_sec=45")) {
			t.Errorf("call: %v", c.Args)
		}
	}
}

func TestAudioCpp_YuE2ExportsItsScoreBesideTheSongAndNamesItInTheManifest(t *testing.T) {
	env := newMusicEnv(t)
	cfg := audioCppProject(t, env, config.GeneratorYuE2, []string{"yue2-3b-q8_0.gguf", "yue2-vae-f16.gguf", "sidecars/yue2-model-config.json", "sidecars/yue2-generation-config.json", "sidecars/yue2-qwen.tiktoken", "sidecars/yue2-vae-config.json"},
		config.Track{ID: "boda", Prompt: "indie pop", Tags: "pop,piano", Lyrics: "[Verse]\nin the evening light"})
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	s := readMusicManifest(t, env.dir).Tracks[0]
	if s.SynthModel != "yue2/yue2-3b-q8_0.gguf" || s.Score == "" || !strings.HasSuffix(s.Score, ".abc") {
		t.Fatalf("the manifest names the score: %+v", s)
	}
	if strings.TrimSuffix(s.Score, ".abc") != strings.TrimSuffix(s.File, ".mp3") {
		t.Errorf("the score is named like the song: %q and %q", s.Score, s.File)
	}
	if b, err := os.ReadFile(filepath.Join(env.dir, s.Score)); err != nil || !strings.Contains(string(b), "K:G") {
		t.Errorf("the score is exported: %v", err)
	}
	// the same run again is a cache hit: the program does not run and the score is still exported
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if audioCppCalls(env) != 1 {
		t.Errorf("a second run makes no song: %d calls", audioCppCalls(env))
	}
	if again := readMusicManifest(t, env.dir).Tracks[0]; again.Score != s.Score {
		t.Errorf("the score stays in the manifest: %+v", again)
	}
}

func TestAudioCpp_AnotherCotMakesTheSongAgain(t *testing.T) {
	env := newMusicEnv(t)
	cfg := audioCppProject(t, env, config.GeneratorYuE2, []string{"yue2-3b-q8_0.gguf", "yue2-vae-f16.gguf", "sidecars/yue2-model-config.json", "sidecars/yue2-generation-config.json", "sidecars/yue2-qwen.tiktoken", "sidecars/yue2-vae-config.json"},
		config.Track{ID: "boda", Prompt: "indie pop", Tags: "pop", Lyrics: "[Verse]\nhi"})
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	cfg.Defaults.Music.Cot = config.YuE2CotOff
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if audioCppCalls(env) != 2 {
		t.Errorf("cot is part of the request: %d calls", audioCppCalls(env))
	}
	if s := readMusicManifest(t, env.dir).Tracks[0]; s.Score != "" {
		t.Errorf("without a plan there is no score: %+v", s)
	}
}

func TestAudioCpp_StableAudioPicksTheModelByKindAndLength(t *testing.T) {
	env := newMusicEnv(t)
	files := []string{"stable-audio-3-small-music-q8_0.gguf", "stable-audio-3-small-sfx-q8_0.gguf", "stable-audio-3-medium-q8_0.gguf"}
	long := 200.0
	cfg := audioCppProject(t, env, config.GeneratorStableAudio, files,
		config.Track{ID: "short", Prompt: "bright synths"}, config.Track{ID: "long", Prompt: "ambient", DurationSeconds: &long})
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	models := map[string]string{}
	for _, s := range readMusicManifest(t, env.dir).Tracks {
		models[s.TrackID] = s.SynthModel
	}
	if models["short"] != "stable-audio/stable-audio-3-small-music-q8_0.gguf" || models["long"] != "stable-audio/stable-audio-3-medium-q8_0.gguf" {
		t.Errorf("models: %v", models)
	}
}

func TestAudioCpp_AGeneratorWithNoModelFailsTheTrackBeforeAnyProgramRuns(t *testing.T) {
	env := newMusicEnv(t)
	cfg := audioCppProject(t, env, config.GeneratorACEMusic, nil, config.Track{ID: "a", Prompt: "p"})
	if _, _, err := env.run(t, cfg, Options{}); err == nil || !strings.Contains(err.Error(), "ace-music") {
		t.Errorf("no model: %v", err)
	}
	if audioCppCalls(env) != 0 {
		t.Error("nothing runs without a model")
	}
}

func TestAudioCpp_TheRunNeedsAudiocppCliAndNeitherACEProgram(t *testing.T) {
	c := musicConfig(config.Track{ID: "a", Prompt: "p"})
	c.Defaults.Music = &config.Music{Generator: config.GeneratorStableAudio}
	got := RequiredBinariesFor(c, "")
	if strings.Join(got, ",") != "audiocpp_cli" {
		t.Errorf("binaries = %v", got)
	}
	c.Defaults.Music = &config.Music{}
	if got := RequiredBinariesFor(c, ""); len(got) == 0 || got[0] != "ace-synth" {
		t.Errorf("ace-step is as before: %v", got)
	}
}
