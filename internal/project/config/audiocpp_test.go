package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// audioCppConfig is a music project of one audio.cpp generator whose models directory holds the files given (names under the generator's folder).
func audioCppConfig(t *testing.T, generator string, installed []string, tracks ...Track) *testProject {
	t.Helper()
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, "sources"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "sources", "s.mp3"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := "models"
	folder := filepath.Join(project, dir, generator)
	for _, f := range installed {
		p := filepath.Join(folder, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := &Config{Project: "p", Output: Output{Mode: ModeMusic}, Tracks: tracks}
	c.Defaults.Music = &Music{Generator: generator, ModelsDir: dir}
	return &testProject{Config: c, dir: project}
}

// testProject is a config with the folder that holds its models and sources.
type testProject struct {
	*Config
	dir string
}

// Validate checks the config against the project folder.
func (p *testProject) Validate() error { return p.Config.ValidateInDir(p.dir) }

var (
	yue2Files = []string{"yue2-3b-q8_0.gguf", "yue2-vae-f16.gguf", "sidecars/yue2-model-config.json", "sidecars/yue2-generation-config.json", "sidecars/yue2-qwen.tiktoken", "sidecars/yue2-vae-config.json"}
	aceFiles  = []string{"ace-music-v1-flash-q4_0.gguf", "ace-music-v1-flash-q8_0.gguf"}
)

func TestAudioCppGenerators_AreValidOwnTheirWeightsAndAskForNoACEStepModel(t *testing.T) {
	cases := map[string]struct {
		files []string
		track Track
	}{
		GeneratorACEMusic:    {aceFiles, Track{ID: "a", Prompt: "warm indie pop", Lyrics: "[Verse]\nhello there"}},
		GeneratorYuE2:        {yue2Files, Track{ID: "a", Prompt: "indie pop", Tags: "pop,piano", Lyrics: "[Verse]\nhello there"}},
		GeneratorStableAudio: {[]string{"stable-audio-3-small-music-q8_0.gguf"}, Track{ID: "a", Prompt: "house music with bright synths"}},
	}
	for gen, tc := range cases {
		c := audioCppConfig(t, gen, tc.files, tc.track)
		if err := c.Validate(); err != nil {
			t.Errorf("%s: %v", gen, err)
			continue
		}
		m := c.Defaults.Music
		if !m.UsesAudioCpp() || m.UsesService() || !m.OwnsWeights() || m.AudioCppFolder() != gen {
			t.Errorf("%s: the generator flags", gen)
		}
		if c.UsesLM() {
			t.Errorf("%s writes the song itself: no ACE-Step language model", gen)
		}
	}
	var none *Music
	if none.UsesAudioCpp() || none.OwnsWeights() || none.AudioCppFolder() != "" {
		t.Error("no music block: ace-step")
	}
}

func TestAudioCppGenerators_AModelThatIsNotInstalledIsSaidWithItsFolder(t *testing.T) {
	c := audioCppConfig(t, GeneratorACEMusic, nil, Track{ID: "a", Prompt: "p"})
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "ace-music generator has no model") || !strings.Contains(err.Error(), "ace-music") {
		t.Errorf("no model: %v", err)
	}
	// yue2 needs its VAE and its four configuration files beside the model, not only the model
	c = audioCppConfig(t, GeneratorYuE2, []string{"yue2-3b-q8_0.gguf"}, Track{ID: "a", Prompt: "p", Tags: "pop", Lyrics: "[Verse]\nhi"})
	err = c.Validate()
	if err == nil || !strings.Contains(err.Error(), "yue2-vae-f16.gguf") || !strings.Contains(err.Error(), "yue2-model-config.json") {
		t.Errorf("yue2 without its sidecars: %v", err)
	}
	// a project of songs the person brought makes none: it asks for no model
	c = audioCppConfig(t, GeneratorACEMusic, nil, Track{ID: "a", Prompt: "p", OwnSong: "mine.mp3"})
	if err := c.Validate(); err != nil && strings.Contains(err.Error(), "no model") {
		t.Errorf("an own song needs no model: %v", err)
	}
}

func TestAudioCppGenerators_WhatTheyCannotDoIsAnErrorThatNamesTheField(t *testing.T) {
	for name, tc := range map[string]struct {
		gen   string
		files []string
		track Track
		want  string
	}{
		"ace cover":        {GeneratorACEMusic, aceFiles, Track{ID: "a", Prompt: "p", Task: TaskCover, Source: "s.mp3"}, "task"},
		"ace reference":    {GeneratorACEMusic, aceFiles, Track{ID: "a", Prompt: "p", Reference: "r.mp3"}, "reference"},
		"ace too long":     {GeneratorACEMusic, aceFiles, Track{ID: "a", Prompt: "p", DurationSeconds: fp(601)}, "duration_seconds"},
		"yue2 instrument":  {GeneratorYuE2, yue2Files, Track{ID: "a", Prompt: "p", Tags: "pop", Instrumental: true}, "lyrics"},
		"yue2 no lyrics":   {GeneratorYuE2, yue2Files, Track{ID: "a", Prompt: "p", Tags: "pop"}, "lyrics"},
		"yue2 remix":       {GeneratorYuE2, yue2Files, Track{ID: "a", Prompt: "p", Tags: "pop", Lyrics: "[Verse]\nhi", Task: TaskRepaint, Source: "s.mp3"}, "task"},
		"sa3 cover":        {GeneratorStableAudio, []string{"stable-audio-3-small-music-q8_0.gguf"}, Track{ID: "a", Prompt: "p", Task: TaskCover, Source: "s.mp3"}, "task"},
		"sa3 repaint span": {GeneratorStableAudio, []string{"stable-audio-3-small-music-q8_0.gguf"}, Track{ID: "a", Prompt: "p", Task: TaskRepaint, Source: "s.mp3"}, "repaint_start and repaint_end"},
		"sa3 too long":     {GeneratorStableAudio, []string{"stable-audio-3-small-music-q8_0.gguf"}, Track{ID: "a", Prompt: "p", DurationSeconds: fp(400)}, "duration_seconds"},
	} {
		err := audioCppConfig(t, tc.gen, tc.files, tc.track).Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want+":") || !strings.Contains(err.Error(), `"a"`) {
			t.Errorf("%s: want an error naming the track and the field %q, got %v", name, tc.want, err)
		}
	}
}

func TestAudioCppGenerators_StableAudioRepaintsARangeAndTheLongerPiecesGoToTheMediumModel(t *testing.T) {
	both := []string{"stable-audio-3-small-music-q8_0.gguf", "stable-audio-3-medium-q8_0.gguf", "stable-audio-3-small-sfx-q8_0.gguf"}
	repaint := Track{ID: "a", Prompt: "tight snare fill", Task: TaskRepaint, Source: "s.mp3", RepaintStart: fp(2.5), RepaintEnd: fp(3.5)}
	if err := audioCppConfig(t, GeneratorStableAudio, both, repaint).Validate(); err != nil {
		t.Errorf("a repaint with its range: %v", err)
	}
	if err := audioCppConfig(t, GeneratorStableAudio, both, Track{ID: "a", Prompt: "ambient", DurationSeconds: fp(300)}).Validate(); err != nil {
		t.Errorf("300 s with the medium model: %v", err)
	}
	m := &Music{Generator: GeneratorStableAudio}
	for _, tc := range []struct {
		kind    string
		seconds float64
		want    string
	}{
		{"", 30, "stable-audio/stable-audio-3-small-music-q8_0.gguf"},
		{"", 120, "stable-audio/stable-audio-3-small-music-q8_0.gguf"},
		{"", 121, "stable-audio/stable-audio-3-medium-q8_0.gguf"},
		{"sfx", 8, "stable-audio/stable-audio-3-small-sfx-q8_0.gguf"},
		{"sfx", 300, "stable-audio/stable-audio-3-small-sfx-q8_0.gguf"},
	} {
		m.Kind = tc.kind
		if got := m.AudioCppModel(both, tc.seconds); got != tc.want {
			t.Errorf("kind %q, %v s: %q, want %q", tc.kind, tc.seconds, got, tc.want)
		}
	}
	m.Kind = ""
	if got := m.AudioCppModel([]string{"stable-audio-3-small-sfx-q8_0.gguf"}, 30); got != "" {
		t.Errorf("only the effects model is installed, and the project asks for music: %q", got)
	}
	// a sound-effects track is as long as the small model reaches
	err := audioCppConfig(t, GeneratorStableAudio, both, Track{ID: "a", Prompt: "rain", DurationSeconds: fp(200)}).Validate()
	if err != nil {
		t.Errorf("music of 200 s is fine: %v", err)
	}
	c := audioCppConfig(t, GeneratorStableAudio, both, Track{ID: "a", Prompt: "rain", DurationSeconds: fp(200)})
	c.Defaults.Music.Kind = StableAudioSFX
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "duration_seconds:") {
		t.Errorf("effects of 200 s: %v", err)
	}
}

func TestAudioCppGenerators_TheQuantisationThatKeepsTheMostIsPicked(t *testing.T) {
	m := &Music{Generator: GeneratorACEMusic}
	if got := m.AudioCppModel([]string{"ace-music-v1-flash-q4_0.gguf", "ace-music-v1-flash-q8_0.gguf"}, 0); got != "ace-music/ace-music-v1-flash-q8_0.gguf" {
		t.Errorf("q8 over q4: %q", got)
	}
	if got := m.AudioCppModel([]string{"ace-music-v1-flash-q4_0.gguf"}, 0); got != "ace-music/ace-music-v1-flash-q4_0.gguf" {
		t.Errorf("only q4: %q", got)
	}
	m = &Music{Generator: GeneratorYuE2}
	if got := m.AudioCppModel(yue2Files, 0); got != "yue2/yue2-3b-q8_0.gguf" {
		t.Errorf("yue2 is the model, never its VAE: %q", got)
	}
}

func TestAudioCppGenerators_CotAndKindAreChecked(t *testing.T) {
	c := audioCppConfig(t, GeneratorYuE2, yue2Files, Track{ID: "a", Prompt: "p", Tags: "pop", Lyrics: "[Verse]\nhi"})
	c.Defaults.Music.Cot = "melody"
	if err := c.Validate(); err != nil {
		t.Errorf("melody: %v", err)
	}
	c.Defaults.Music.Cot = "plan"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "defaults.music.cot") {
		t.Errorf("a cot that does not exist: %v", err)
	}
	c = audioCppConfig(t, GeneratorStableAudio, []string{"stable-audio-3-small-music-q8_0.gguf"}, Track{ID: "a", Prompt: "p"})
	c.Defaults.Music.Kind = "voice"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "defaults.music.kind") {
		t.Errorf("a kind that does not exist: %v", err)
	}
	c = audioCppConfig(t, GeneratorACEMusic, aceFiles, Track{ID: "a", Prompt: "p"})
	c.Defaults.Music.Cot = "full"
	if err := c.Validate(); err != nil || len(c.Warnings) == 0 {
		t.Errorf("a cot on another generator is a warning, not an error: %v %v", err, c.Warnings)
	}
}
