package pipeline

import (
	"slices"
	"testing"

	"veritmo/internal/project/config"
	"veritmo/internal/speech/tts"
)

// A video where nobody speaks does not ask for the voice program (the smallest install does not have it); one line of narration does.
func TestASilentVideoNeedsNoVoiceProgram(t *testing.T) {
	two := 2.0
	cfg := &config.Config{Output: config.Output{Mode: config.ModeVideo}, Scenes: []config.Scene{{ID: "a", SilenceSeconds: &two}}}
	if !cfg.Scenes[0].IsSilent() {
		t.Fatal("a scene with silence_seconds is silent")
	}
	if slices.Contains(RequiredBinariesFor(cfg, ""), tts.Binary) {
		t.Errorf("silent: %v", RequiredBinariesFor(cfg, ""))
	}
	cfg.Scenes = append(cfg.Scenes, config.Scene{ID: "b", TTSText: "hello"})
	if !slices.Contains(RequiredBinariesFor(cfg, ""), tts.Binary) {
		t.Error("a narrated scene needs it")
	}
	if slices.Contains(RequiredBinariesFor(cfg, "a"), tts.Binary) {
		t.Error("only the silent one")
	}
}
