package pipeline

import (
	"context"
	"io"
	"slices"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

func TestMaxVRAMRunnerCapsOnlySdAndOnlyOnce(t *testing.T) {
	fake := runner.NewFakeRunner()
	r := maxVRAMRunner{r: fake, gib: 7}
	ctx := context.Background()
	_, _ = r.Run(ctx, "sd", []string{"-m", "x"})
	_, _ = r.Run(ctx, "/opt/veritmo/bin/sd-ideogram", []string{"-m", "x"})
	_, _ = r.Run(ctx, "sd", []string{"-m", "x", "--max-vram", "5"})
	_, _ = r.Run(ctx, "ffmpeg", []string{"-i", "a"})
	calls := fake.Calls()
	if len(calls) != 4 {
		t.Fatalf("calls = %d", len(calls))
	}
	if !slices.Equal(calls[0].Args, []string{"-m", "x", "--max-vram", "7"}) || !slices.Equal(calls[1].Args, []string{"-m", "x", "--max-vram", "7"}) {
		t.Errorf("sd was not capped: %v / %v", calls[0].Args, calls[1].Args)
	}
	if !slices.Equal(calls[2].Args, []string{"-m", "x", "--max-vram", "5"}) {
		t.Errorf("a call that has a cap kept its own: %v", calls[2].Args)
	}
	if !slices.Equal(calls[3].Args, []string{"-i", "a"}) {
		t.Errorf("another program was given the cap: %v", calls[3].Args)
	}
}

func plannerCfg(a config.Animate) *config.Config {
	return &config.Config{Output: config.Output{Mode: config.ModeVideo, File: "out/a.mp4"}, Defaults: config.Defaults{Animate: &a}}
}

// The clip engine runs in the low-VRAM mode where the capability table says the card does not take it as it is but takes it in that mode, and not otherwise:
// 8 and 12 GB cards run H3 in the low mode, a card of 16 GB runs it as it is, and a machine whose RAM cannot hold the offloaded model does not get the mode.
func TestThePlannerChoosesTheLowModeOfAClipEngineFromTheMeasuredFigures(t *testing.T) {
	mb := func(v int) *int { return &v }
	table := capability.Table{{ID: "video.minimax-h3-q4", Area: "video", Backends: []string{"cuda"}, VRAMMB: mb(14336), VRAMLowModeMB: mb(7000), RAMLowModeMB: 20000, RAMMB: 24576}}
	cases := []struct {
		name         string
		card, ram    int
		engine       string
		wantLowVideo bool
	}{
		{"8 GB card", 8151, 62000, config.EngineMiniMaxH3, true},
		{"12 GB card", 12282, 62000, config.EngineMiniMaxH3, true},
		{"16 GB card", 16311, 62000, config.EngineMiniMaxH3, false},
		{"8 GB card, RAM that cannot hold the offloaded model", 8151, 16000, config.EngineMiniMaxH3, false},
		{"an engine the table has no low figures for", 8151, 62000, config.EngineLTX, false},
	}
	for _, c := range cases {
		cfg := plannerCfg(config.Animate{Engine: c.engine})
		opts := Options{Capability: table, RAMMB: c.ram, TotalVRAMMB: func(string) (int, error) { return c.card, nil }}
		applyPlannedLowMode(cfg, opts, nil, nil, events.New(io.Discard, true))
		if cfg.Defaults.LowVRAMVideo != c.wantLowVideo {
			t.Errorf("%s: LowVRAMVideo = %v, want %v", c.name, cfg.Defaults.LowVRAMVideo, c.wantLowVideo)
		}
	}
}

// When the plan splits the work, the clips are judged by the cards that take them: a card of 8 GB that only draws does not put them in the low mode.
func TestACardThatOnlyDrawsDoesNotPutTheClipsInTheLowMode(t *testing.T) {
	mb := func(v int) *int { return &v }
	table := capability.Table{{ID: "video.minimax-h3-q4", Area: "video", Backends: []string{"cuda"}, VRAMMB: mb(14336), VRAMLowModeMB: mb(7000), RAMLowModeMB: 20000, RAMMB: 24576}}
	vram := map[string]int{"0": 16311, "1": 8151}
	opts := Options{Capability: table, RAMMB: 62000, TotalVRAMMB: func(g string) (int, error) { return vram[g], nil }}
	for _, c := range []struct {
		animate []string
		want    bool
	}{{[]string{"0"}, false}, {[]string{"0", "1"}, true}, {nil, true}} {
		cfg := plannerCfg(config.Animate{Engine: config.EngineMiniMaxH3})
		applyPlannedLowMode(cfg, opts, []string{"0", "1"}, c.animate, events.New(io.Discard, true))
		if cfg.Defaults.LowVRAMVideo != c.want {
			t.Errorf("clips on %v: LowVRAMVideo = %v, want %v", c.animate, cfg.Defaults.LowVRAMVideo, c.want)
		}
	}
}

func TestTheMemoryModeIsLowOnlyWhenPartOfTheModelsStaysInTheRAM(t *testing.T) {
	cfg := plannerCfg(config.Animate{Engine: config.EngineMiniMaxH3})
	if got := memoryMode(cfg); got != "normal" {
		t.Errorf("mode = %q", got)
	}
	applyAskedLowVRAM(cfg, Options{LowVRAM: true}, events.New(io.Discard, true))
	if got := memoryMode(cfg); got != "low" {
		t.Errorf("mode = %q", got)
	}
}

func TestVideoRowIDFollowsTheEngine(t *testing.T) {
	for want, a := range map[string]config.Animate{
		"video.minimax-h3-q4": {Engine: config.EngineMiniMaxH3},
		"video.ltx23-q4":      {Engine: config.EngineLTX},
		"video.wan22-a14b-q4": {Engine: config.EngineWan, HighNoiseDiffusionModel: "high.gguf"},
		"video.wan22-5b-q8":   {Engine: config.EngineWan, DiffusionModel: "wan2.2-ti2v-5b-Q8_0.gguf"},
		"video.wan22-5b-q4":   {Engine: config.EngineWan, DiffusionModel: "wan2.2-ti2v-5b-Q4_K_M.gguf"},
	} {
		if got := videoRowID(plannerCfg(a)); got != want {
			t.Errorf("%+v: %s, want %s", a, got, want)
		}
	}
	if videoRowID(&config.Config{Output: config.Output{Mode: config.ModeImages}}) != "" {
		t.Error("a project with no clips has no video row")
	}
}

// An Ideogram retouch follows the same rule as a clip: the low mode of the pictures only where the table has measured figures for the card.
func TestThePlannerChoosesTheLowModeOfAnIdeogramRetouch(t *testing.T) {
	mb := func(v int) *int { return &v }
	table := capability.Table{{ID: "retouch.ideogram-4-6-q4", Area: "retouch", Backends: []string{"cuda"}, VRAMMB: mb(12288), VRAMLowModeMB: mb(6900), RAMLowModeMB: 8192, RAMMB: 8192}}
	for _, c := range []struct {
		card int
		want bool
	}{{8151, true}, {16311, false}} {
		cfg := &config.Config{Output: config.Output{Mode: config.ModeImages}, Defaults: config.Defaults{ModelSet: &config.ModelSet{Ideogram: true, Edit: true, DiffusionModel: "ideogram-4.6-Q4_K_M.gguf"}}}
		applyPlannedLowMode(cfg, Options{Capability: table, RAMMB: 32000, TotalVRAMMB: func(string) (int, error) { return c.card, nil }}, nil, nil, events.New(io.Discard, true))
		if cfg.Defaults.LowVRAM != c.want || cfg.Defaults.LowVRAMVideo {
			t.Errorf("%d MB card: LowVRAM = %v, LowVRAMVideo = %v", c.card, cfg.Defaults.LowVRAM, cfg.Defaults.LowVRAMVideo)
		}
	}
}
