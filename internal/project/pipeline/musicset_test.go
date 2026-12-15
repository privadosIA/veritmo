package pipeline

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/events"
	"veritmo/internal/project/config"
)

func musicSetProject(t *testing.T) (*config.Config, string) {
	t.Helper()
	dir := t.TempDir()
	models := filepath.Join(dir, "models", "music")
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"Qwen3-Embedding-0.6B-Q8_0.gguf", "vae-BF16.gguf", "acestep-v15-turbo-Q4_K_M.gguf", "acestep-5Hz-lm-4B-Q5_K_M.gguf",
		"acestep-v15-xl-turbo-Q8_0.gguf", "acestep-5Hz-lm-1.7B-Q8_0.gguf"} {
		if err := os.WriteFile(filepath.Join(models, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config.Config{Project: "songs", Output: config.Output{Mode: config.ModeMusic},
		Defaults: config.Defaults{Music: &config.Music{ModelsDir: "models/music"}}, Tracks: []config.Track{{ID: "a", Prompt: "p"}}}
	if err := cfg.ValidateInDir(dir); err != nil {
		t.Fatal(err)
	}
	return cfg, dir
}

// A music run that does not name its models uses the package that fits the card it runs on, and says so; on a card that holds the full set it changes nothing, and
// when the memory cannot be read neither.
func TestAMusicRunTakesThePackageOfItsCard(t *testing.T) {
	cases := []struct {
		name  string
		mb    func(string) (int, error)
		gpus  []string
		synth string
		lm    string
		said  bool
	}{
		{"8 GB card", func(string) (int, error) { return 8151, nil }, []string{"1"}, "acestep-v15-turbo-Q4_K_M.gguf", "acestep-5Hz-lm-4B-Q5_K_M.gguf", true},
		{"12 GB card", func(string) (int, error) { return 12282, nil }, []string{"0"}, "acestep-v15-xl-turbo-Q8_0.gguf", "acestep-5Hz-lm-1.7B-Q8_0.gguf", false},
		{"unreadable memory", func(string) (int, error) { return 0, os.ErrNotExist }, []string{"0"}, "acestep-v15-xl-turbo-Q8_0.gguf", "acestep-5Hz-lm-1.7B-Q8_0.gguf", false},
		{"no card pinned", func(id string) (int, error) {
			if id != "" {
				t.Errorf("asked for card %q with none pinned", id)
			}
			return 8188, nil
		}, nil, "acestep-v15-turbo-Q4_K_M.gguf", "acestep-5Hz-lm-4B-Q5_K_M.gguf", true},
		{"two cards: the smaller one counts", func(id string) (int, error) {
			if id == "0" {
				return 12282, nil
			}
			return 8151, nil
		}, []string{"0", "1"}, "acestep-v15-turbo-Q4_K_M.gguf", "acestep-5Hz-lm-4B-Q5_K_M.gguf", true},
	}
	for _, c := range cases {
		cfg, dir := musicSetProject(t)
		var buf bytes.Buffer
		applyMusicSetForCard(cfg, Options{Dir: dir, TotalVRAMMB: c.mb}, c.gpus, events.New(&buf, true))
		m := cfg.Defaults.Music
		if m.ResolvedSynth() != c.synth || m.ResolvedLM() != c.lm {
			t.Errorf("%s: %s and %s", c.name, m.ResolvedSynth(), m.ResolvedLM())
		}
		if said := strings.Contains(buf.String(), "music package"); said != c.said {
			t.Errorf("%s: said the package = %v, want %v (%s)", c.name, said, c.said, buf.String())
		}
	}
}

// A video project whose soundtrack is generated takes the package of its card too: generateBGM resolves the same models.
func TestAGeneratedSoundtrackTakesThePackageOfItsCardToo(t *testing.T) {
	cfg, dir := musicSetProject(t)
	cfg.Output.Mode = config.ModeVideo
	cfg.BGM = &config.BGM{Prompt: "calm piano"}
	if !cfg.BGM.Generated() {
		t.Skip("a BGM with a prompt is not generated in this build of the config")
	}
	var buf bytes.Buffer
	applyMusicSetForCard(cfg, Options{Dir: dir, TotalVRAMMB: func(string) (int, error) { return 8151, nil }}, []string{"1"}, events.New(&buf, true))
	if got := cfg.Defaults.Music.ResolvedSynth(); got != "acestep-v15-turbo-Q4_K_M.gguf" {
		t.Errorf("synth = %s", got)
	}
}

func TestOnlyACardOf8GBRunsThePicturesInTheLowVRAMMode(t *testing.T) {
	for _, c := range []struct {
		mb   int
		want bool
	}{{8151, true}, {8192, true}, {6144, false}, {4096, false}, {12288, false}, {16384, false}} {
		cfg := &config.Config{}
		var buf bytes.Buffer
		applyLowVRAMForCard(cfg, Options{TotalVRAMMB: func(string) (int, error) { return c.mb, nil }}, []string{"0"}, events.New(&buf, true))
		if cfg.Defaults.LowVRAM != c.want {
			t.Errorf("%d MB: LowVRAM = %v, want %v", c.mb, cfg.Defaults.LowVRAM, c.want)
		}
	}
	cfg := &config.Config{}
	applyLowVRAMForCard(cfg, Options{TotalVRAMMB: func(string) (int, error) { return 0, errors.New("no nvidia-smi") }}, nil, events.New(&bytes.Buffer{}, true))
	if cfg.Defaults.LowVRAM {
		t.Error("a memory that cannot be read must change nothing")
	}
}

func TestTheLowVRAMModeIsOnlyForcedWhenTheRunAsksForIt(t *testing.T) {
	var buf bytes.Buffer
	cfg := &config.Config{}
	applyAskedLowVRAM(cfg, Options{}, events.New(&buf, true))
	if cfg.Defaults.LowVRAM || cfg.Defaults.LowVRAMVideo {
		t.Fatal("a run that did not ask for it is in the low-VRAM mode")
	}
	applyAskedLowVRAM(cfg, Options{LowVRAM: true}, events.New(&buf, true))
	if !cfg.Defaults.LowVRAM || !cfg.Defaults.LowVRAMVideo {
		t.Errorf("asked, but %+v", cfg.Defaults)
	}
}
