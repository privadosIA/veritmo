package generation

import (
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

func ltxBase() *config.Config {
	return &config.Config{Project: "base", Output: config.Output{Mode: config.ModeVideo}, Defaults: config.Defaults{Model: "models/mine.safetensors", Animate: &config.Animate{Engine: config.EngineLTX}}}
}

func TestFillEngine_CompletesWhatTheBaseLeavesEmptyAndNothingElse(t *testing.T) {
	e := catalogEntryByID(t, idLTX)
	e.Installed = true
	s := genServer(t, []catalogEntry{e})
	roles := rolesByName(e)

	cfg := ltxBase()
	notes, err := s.FillEngine(cfg, "mi-clip")
	if err != nil {
		t.Fatal(err)
	}
	a := cfg.Defaults.Animate
	if cfg.Output.File != "out/mi-clip.mp4" || a.DiffusionModel != "models/video/"+roles["model"] || a.LLM != "models/video/"+roles["text_encoder"] ||
		a.VAE != "models/video/"+roles["vae"] || a.AudioVAE != "models/video/"+roles["audio_vae"] || a.Connectors != "models/video/"+roles["connectors"] {
		t.Fatalf("filled: %q %+v", cfg.Output.File, a)
	}
	if len(notes) != 6 || !strings.Contains(strings.Join(notes, "\n"), "defaults.animate.vae was not set") {
		t.Fatalf("one note for each thing filled: %v", notes)
	}

	// what the base writes stays, and only the rest is filled
	cfg = ltxBase()
	cfg.Output.File = "out/mine.mp4"
	cfg.Defaults.Animate.VAE = "models/mine/vae.safetensors"
	notes, err = s.FillEngine(cfg, "mi-clip")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Output.File != "out/mine.mp4" || cfg.Defaults.Animate.VAE != "models/mine/vae.safetensors" || cfg.Defaults.Animate.Connectors == "" || len(notes) != 4 {
		t.Fatalf("%q %+v %v", cfg.Output.File, cfg.Defaults.Animate, notes)
	}

	// a base that names everything is left as it is, and a project with no animation only gets its output
	full := ltxBase()
	full.Output.File = "out/x.mp4"
	*full.Defaults.Animate = config.Animate{Engine: config.EngineLTX, DiffusionModel: "a", LLM: "b", VAE: "c", AudioVAE: "d", Connectors: "e"}
	if notes, err := s.FillEngine(full, "x"); err != nil || len(notes) != 0 {
		t.Fatalf("%v %v", notes, err)
	}
	still := &config.Config{Output: config.Output{Mode: config.ModeVideo}, Defaults: config.Defaults{Model: "models/mine.safetensors"}}
	if notes, err := s.FillEngine(still, "still"); err != nil || still.Output.File != "out/still.mp4" || len(notes) != 1 {
		t.Fatalf("%v %v %q", notes, err, still.Output.File)
	}
}

func TestFillEngine_AnEngineThatIsNotInstalledIsSaidByItsName(t *testing.T) {
	e := catalogEntryByID(t, idLTX)
	e.Installed = false
	s := genServer(t, []catalogEntry{e})
	cfg := ltxBase()
	_, err := s.FillEngine(cfg, "x")
	if err == nil || !strings.Contains(err.Error(), "ltx-2.3") || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("%v", err)
	}
	// ... but a base that names the files has no need of it
	cfg = ltxBase()
	*cfg.Defaults.Animate = config.Animate{Engine: config.EngineLTX, DiffusionModel: "a", LLM: "b", VAE: "c", AudioVAE: "d", Connectors: "e"}
	if _, err := s.FillEngine(cfg, "x"); err != nil {
		t.Fatal(err)
	}
}

func TestFillEngine_AProjectThatNamesNoImageModelGetsTheBestInstalledOne(t *testing.T) {
	var cat []catalogEntry
	for _, e := range catalogForTest(nil) {
		e.Installed = true
		cat = append(cat, e)
	}
	want := stillEntry(cat, machine(16384, 32))
	if want == nil {
		t.Skip("no image model of the catalog fits the test machine")
	}
	s := genServer(t, []catalogEntry{*want}) // the one it picks, alone: the others need folders of their own

	// a project of a song: no model, no sampler, no steps; the video's own resolution stays
	cfg := &config.Config{Output: config.Output{Mode: config.ModeVideo}, Defaults: config.Defaults{Resolution: "768x416"}}
	notes, err := s.FillEngine(cfg, "song")
	if err != nil {
		t.Fatal(err)
	}
	d := cfg.Defaults
	if (d.Model == "") == (d.ModelSet == nil) || d.Sampler == "" || d.Steps <= 0 || d.Resolution != "768x416" {
		t.Fatalf("the model, the sampler and the steps are filled and the resolution is not: %+v", d)
	}
	path := d.Model
	field := "defaults.model"
	if d.ModelSet != nil {
		path, field = d.ModelSet.DiffusionModel, "defaults.model_set.diffusion_model"
	}
	if joined := strings.Join(notes, "\n"); !strings.Contains(joined, field+" was not set: "+path) || !strings.HasPrefix(path, "models/") {
		t.Fatalf("it says the field and the path it was given, as the notes of the engine's files do: %v", notes)
	}

	// what the project says stays
	cfg = &config.Config{Output: config.Output{Mode: config.ModeVideo, File: "out/x.mp4"}, Defaults: config.Defaults{Model: "models/mine.safetensors", Sampler: "heun", Steps: 7}}
	if notes, err := s.FillEngine(cfg, "x"); err != nil || len(notes) != 0 || cfg.Defaults.Model != "models/mine.safetensors" || cfg.Defaults.Sampler != "heun" || cfg.Defaults.Steps != 7 {
		t.Fatalf("%v %v %+v", notes, err, cfg.Defaults)
	}
}

func TestFillEngine_WithNoImageModelInstalledItSaysSo(t *testing.T) {
	s := genServer(t, nil)
	cfg := &config.Config{Output: config.Output{Mode: config.ModeVideo, File: "out/x.mp4"}}
	notes, err := s.FillEngine(cfg, "x")
	if err != nil || len(notes) != 1 || !strings.Contains(notes[0], "no image model is installed") || cfg.Defaults.Model != "" {
		t.Fatalf("%v %v %+v", notes, err, cfg.Defaults)
	}
}

func TestImageChoices_TellWhatEachInstalledModelMeansHere(t *testing.T) {
	var cat []catalogEntry
	for _, e := range catalogForTest(nil) {
		e.Installed = true
		cat = append(cat, e)
	}
	want := stillEntry(cat, machine(16384, 32))
	if want == nil {
		t.Skip("no image model of the catalog fits the test machine")
	}
	s := genServer(t, []catalogEntry{*want})
	cfg := &config.Config{Output: config.Output{Mode: config.ModeVideo}, Defaults: config.Defaults{Resolution: "768x416"}}
	if _, err := s.FillEngine(cfg, "song"); err != nil {
		t.Fatal(err)
	}
	got := s.ImageChoices(cfg)
	if len(got) != 1 {
		t.Fatalf("only the installed one is listed: %+v", got)
	}
	c := got[0]
	if c.ID != want.ID || !c.Current || !c.Default || !c.Fits || c.Value == "" || c.Steps <= 0 || c.SecondsPerPicture <= 0 || c.VRAMMB != want.VRAMMB {
		t.Fatalf("what choosing it means: %+v", c)
	}

	// one that does not fit the card is listed, with why
	small := genServer(t, []catalogEntry{*want})
	small.GenMachine = func() planMachine { return machine(1024, 32) }
	if got := small.ImageChoices(cfg); len(got) != 1 || got[0].Fits || got[0].Reason == "" {
		t.Errorf("a model the card cannot run says so: %+v", got)
	}
}

func TestFillEngineWith_TheModelTheRequestChoseReplacesTheOneTheProjectNamed(t *testing.T) {
	var cat []catalogEntry
	for _, e := range catalogForTest(nil) {
		e.Installed = true
		cat = append(cat, e)
	}
	want := stillEntry(cat, machine(16384, 32))
	if want == nil {
		t.Skip("no image model of the catalog fits the test machine")
	}
	ltx := catalogEntryByID(t, idLTX)
	ltx.Installed = true
	s := genServer(t, []catalogEntry{*want, ltx})
	cfg := &config.Config{Output: config.Output{Mode: config.ModeVideo, File: "out/x.mp4"}, Defaults: config.Defaults{Model: "models/other.safetensors", Sampler: "heun", Steps: 99}}
	notes, err := s.FillEngineWith(cfg, "x", want.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Defaults.Model == "models/other.safetensors" && cfg.Defaults.ModelSet == nil || cfg.Defaults.Steps == 99 || cfg.Defaults.Sampler != "heun" {
		t.Errorf("the chosen model brings its own steps and keeps the sampler: %+v", cfg.Defaults)
	}
	if !strings.Contains(strings.Join(notes, "\n"), "is the image_model you chose") {
		t.Errorf("it says so: %v", notes)
	}
	// an id that cannot be used says why and changes nothing
	before := cfg.Defaults
	for id, why := range map[string]string{"nope": "not in the catalog", "video-ltx-2-3-distilled-q4": "not a model that draws"} {
		if _, err := s.FillEngineWith(cfg, "x", id); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v, want %q", id, err, why)
		}
	}
	if cfg.Defaults.Model != before.Model || cfg.Defaults.Steps != before.Steps {
		t.Errorf("a refused id changed the project: %+v", cfg.Defaults)
	}
}

func TestUseAnimationEngine_SwitchesTheBlockAndKeepsTheSameEngine(t *testing.T) {
	h3 := catalogEntryByID(t, idMiniMax)
	h3.Installed = true
	s := genServer(t, []catalogEntry{h3})

	// a project that animates with LTX 2.3 and its own LoRA is given MiniMax H3 alone, with its files filled in
	cfg := ltxBase()
	cfg.Defaults.Animate.LoRAs = []config.LoRA{{File: "models/lora/mine.safetensors"}}
	UseAnimationEngine(cfg, config.EngineMiniMaxH3)
	if _, err := s.FillEngine(cfg, "x"); err != nil {
		t.Fatal(err)
	}
	a := cfg.Defaults.Animate
	if a.Engine != config.EngineMiniMaxH3 || len(a.LoRAs) != 0 || a.DiffusionModel == "" || a.AudioVAE == "" {
		t.Fatalf("%+v", a)
	}

	// the same engine keeps what the project wrote
	cfg = ltxBase()
	cfg.Defaults.Animate.VAE = "models/mine/vae.safetensors"
	UseAnimationEngine(cfg, config.EngineLTX)
	if cfg.Defaults.Animate.VAE != "models/mine/vae.safetensors" {
		t.Fatalf("%+v", cfg.Defaults.Animate)
	}

	// a project with no animation gets it, and an engine that is not installed is said by its name
	none := &config.Config{Output: config.Output{Mode: config.ModeVideo}, Defaults: config.Defaults{Model: "models/mine.safetensors"}}
	UseAnimationEngine(none, config.EngineLTX)
	if none.Defaults.Animate == nil || none.Defaults.Animate.Engine != config.EngineLTX {
		t.Fatalf("%+v", none.Defaults.Animate)
	}
	if _, err := s.FillEngine(none, "x"); err == nil || !strings.Contains(err.Error(), "ltx-2.3") {
		t.Fatalf("%v", err)
	}
}
