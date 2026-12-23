package pipeline

import (
	"testing"

	"veritmo/internal/platform/cache"
	"veritmo/internal/project/config"
)

func TestPlaybackForwardHoldsAndChangesTheKey(t *testing.T) {
	cfg := func(playback string) *config.Config {
		return &config.Config{Defaults: config.Defaults{Animate: &config.Animate{Engine: config.EngineLTX, Resolution: "768x416", Frames: 97, Playback: playback}}}
	}
	scene := config.Scene{ID: "s", Animate: true, MotionPrompt: "walks"}
	key := func(playback string) string { return cache.AnimateHash(SceneAnimateParams(cfg(playback), scene, "")) }
	if key("") != key("loop") || key("") == key("forward") {
		t.Errorf("keys: none %s, loop %s, forward %s", key(""), key("loop"), key("forward"))
	}
	if got := animatedDuration(cfg("forward").Defaults.Animate, scene); got != 97.0/24 {
		t.Errorf("forward lasts %v s", got)
	}
	if got := animatedDuration(cfg("").Defaults.Animate, scene); got != 192.0/24 {
		t.Errorf("forward and back lasts %v s", got)
	}
}

// The keys a project without playback had before the field existed (taken from the code of commit b6b8a1ae).
func TestKeysWithoutPlaybackDoNotChange(t *testing.T) {
	for engine, want := range map[string]string{
		"":                       "717c6fab55d476bcf38f314b6e84d517daa3eefe39788d9731c479be68b886bb",
		config.EngineLTX:         "5f3515b5b03b6e0c440faddce5457f415c3b330077e32bf2266b5573d9454a6c",
		config.EngineMiniMaxH3:   "2014efbeaeb9321eb4832895812506101b2e3e743f54163ad76e4bd4986086b5",
		config.EngineAnimateDiff: "669cc34c756f99ed8dcd6fa569c2f9fd661f92ea4e952105d36097d2b362619f",
	} {
		cfg := &config.Config{Defaults: config.Defaults{Animate: &config.Animate{Engine: engine, Resolution: "768x416", Frames: 33}}}
		s := config.Scene{ID: "s", Animate: true, MotionPrompt: "walks"}
		if got := cache.AnimateHash(SceneAnimateParams(cfg, s, "")); got != want {
			t.Errorf("%q: %s, want %s", engine, got, want)
		}
	}
}

func TestASceneOverridesPlayback(t *testing.T) {
	for _, c := range []struct {
		project, scene string
		forward        bool
	}{{"", "", false}, {"", "forward", true}, {"forward", "", true}, {"forward", "loop", false}} {
		a := &config.Animate{Engine: config.EngineLTX, Playback: c.project}
		s := config.Scene{ID: "s", Animate: true, Playback: c.scene}
		if got := s.PlaysForward(a.ForScene(s)); got != c.forward {
			t.Errorf("project %q, scene %q: forward %v", c.project, c.scene, got)
		}
	}
}
