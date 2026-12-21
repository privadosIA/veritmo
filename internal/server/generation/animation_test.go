package generation

import (
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

func animatedBase() *config.Config {
	return &config.Config{Project: "base", Output: config.Output{Mode: config.ModeVideo}, Defaults: config.Defaults{Resolution: "1280x720"},
		Scenes: []config.Scene{{ID: "b01", Prompt: "a woman", Animate: true, MotionPrompt: "she turns"}}}
}

// A project with animated scenes that names no engine gets the one this machine has installed, with its files, and says what it wrote.
func TestCompleteAnimation_GivesTheInstalledEngineToAProjectThatNamesNone(t *testing.T) {
	e := catalogEntryByID(t, idLTX)
	e.Installed = true
	s := genServer(t, []catalogEntry{e})
	roles := rolesByName(e)

	cfg := animatedBase()
	notes, err := s.CompleteAnimation(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a := cfg.Defaults.Animate
	if a == nil || a.Engine != config.EngineLTX || a.DiffusionModel != "models/video/"+roles["model"] || a.Connectors != "models/video/"+roles["connectors"] {
		t.Fatalf("animate = %+v", a)
	}
	if got := strings.Join(notes, "\n"); !strings.Contains(got, "defaults.animate.engine was not set: ltx-2.3") || !strings.Contains(got, "defaults.animate.vae was not set") {
		t.Errorf("notes = %v", notes)
	}
	if cfg.Defaults.Resolution != "1280x720" {
		t.Errorf("the project's own settings were touched: %+v", cfg.Defaults)
	}
}

// What the project writes stays: the resolution of its animation, the files it names; only what it leaves out is filled.
func TestCompleteAnimation_KeepsWhatTheProjectNamesAndFillsTheRest(t *testing.T) {
	e := catalogEntryByID(t, idLTX)
	e.Installed = true
	s := genServer(t, []catalogEntry{e})

	cfg := animatedBase()
	cfg.Defaults.Animate = &config.Animate{Engine: config.EngineLTX, DiffusionModel: "models/mine/ltx-fp8.safetensors", Resolution: "512x320"}
	if _, err := s.CompleteAnimation(cfg); err != nil {
		t.Fatal(err)
	}
	a := cfg.Defaults.Animate
	if a.DiffusionModel != "models/mine/ltx-fp8.safetensors" || a.Resolution != "512x320" || a.VAE == "" || a.Connectors == "" {
		t.Fatalf("animate = %+v", a)
	}
}

// A project with no animated scene is left as it is, and a machine with no engine says which to install.
func TestCompleteAnimation_LeavesAStillProjectAndNamesWhatToInstall(t *testing.T) {
	e := catalogEntryByID(t, idLTX)
	e.Installed = true
	s := genServer(t, []catalogEntry{e})
	still := animatedBase()
	still.Scenes[0].Animate = false
	if notes, err := s.CompleteAnimation(still); err != nil || len(notes) != 0 || still.Defaults.Animate != nil {
		t.Fatalf("%v %v %+v", notes, err, still.Defaults.Animate)
	}

	e.Installed = false
	s = genServer(t, []catalogEntry{e})
	_, err := s.CompleteAnimation(animatedBase())
	if err == nil || !strings.Contains(err.Error(), "install LTX 2.3") {
		t.Fatalf("%v", err)
	}
}
