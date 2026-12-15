package pipeline

import (
	"testing"

	"veritmo/internal/project/config"
)

func previewCfg() *config.Config {
	one := 5
	return &config.Config{
		Output:   config.Output{Mode: config.ModeVideo, File: "out/demo.mp4"},
		Defaults: config.Defaults{Animate: &config.Animate{Resolution: "832x480"}},
		Scenes: []config.Scene{
			{ID: "a", Animate: true, Seed: &one},
			{ID: "b", Animate: true, Animation: &config.SceneAnimation{Resolution: "1280x704", Frames: 49}},
			{ID: "still"},
		},
	}
}

func TestPreviewConfig_HalvesTheClipKeepsTheSeedAndTheRealVideo(t *testing.T) {
	cfg := previewCfg()
	seed, err := PreviewConfig(cfg, "a")
	if err != nil || seed != 5 {
		t.Fatalf("seed %d, err %v", seed, err)
	}
	if got := cfg.Scenes[0].Animation.Resolution; got != "416x240" {
		t.Errorf("resolution = %s", got)
	}
	if cfg.Output.File != "out/preview-demo.mp4" || !PreviewName(cfg.Output.File) {
		t.Errorf("the preview must not write the real video: %s", cfg.Output.File)
	}
	if cfg.Defaults.Animate.Resolution != "832x480" || cfg.Scenes[1].Animation.Resolution != "1280x704" {
		t.Error("the preview changed more than the scene it is of")
	}
}

func TestPreviewConfig_KeepsTheScenesOwnSettingsAndPicksASeedWhenItHasNone(t *testing.T) {
	cfg := previewCfg()
	seed, err := PreviewConfig(cfg, "b")
	if err != nil {
		t.Fatal(err)
	}
	if a := cfg.Scenes[1].Animation; a.Resolution != "640x352" || a.Frames != 49 {
		t.Errorf("animation = %+v", a)
	}
	if cfg.Scenes[1].Seed == nil || int64(*cfg.Scenes[1].Seed) != seed || seed < 0 {
		t.Errorf("the seed the preview uses must be the one it says: %d / %v", seed, cfg.Scenes[1].Seed)
	}
}

func TestPreviewConfig_RefusesWhatHasNoClipToPreview(t *testing.T) {
	for name, tc := range map[string]struct {
		only string
		edit func(*config.Config)
	}{
		"no scene":      {"", nil},
		"unknown scene": {"zzz", nil},
		"a still scene": {"still", nil},
		"not a video":   {"a", func(c *config.Config) { c.Output.Mode = config.ModeImages }},
	} {
		cfg := previewCfg()
		if tc.edit != nil {
			tc.edit(cfg)
		}
		if _, err := PreviewConfig(cfg, tc.only); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestHalfOfRoundsToWhatVideoModelsTake(t *testing.T) {
	for in, want := range map[int]int{832: 416, 480: 240, 1280: 640, 704: 352, 768: 384, 416: 208, 100: 64, 64: 64} {
		if got := halfOf(in); got != want {
			t.Errorf("halfOf(%d) = %d, want %d", in, got, want)
		}
	}
}
