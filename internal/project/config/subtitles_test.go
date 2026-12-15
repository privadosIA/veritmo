package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSubtitlesNeedAnAssFileOfTheSources(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sources"), 0o755)
	os.WriteFile(filepath.Join(dir, "sources", "l.ass"), []byte("x"), 0o644)
	stat := func(p string) string { return filepath.Join(dir, p) }
	for name, file := range map[string]string{"a path": "../l.ass", "not ass": "l.srt", "missing": "gone.ass", "empty": ""} {
		cfg := &Config{Output: Output{Mode: ModeVideo}, Subtitles: &Subtitles{File: file}}
		if errs := cfg.validateSubtitles(stat); len(errs) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
	cfg := &Config{Output: Output{Mode: ModeVideo}, Subtitles: &Subtitles{File: "l.ass"}}
	if errs := cfg.validateSubtitles(stat); len(errs) != 0 {
		t.Errorf("%v", errs)
	}
	cfg.Output.Mode = ModeImages
	if errs := cfg.validateSubtitles(stat); len(errs) == 0 {
		t.Error("subtitles accepted outside video mode")
	}
}
