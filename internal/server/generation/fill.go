package generation

// fill.go: what a project that names an animation engine leaves empty is completed with the files the machine has installed for it, so a base
// that only says `engine: ltx-2.3` can be made; what the project writes itself is never touched.

import (
	"fmt"

	"veritmo/internal/platform/reason"
	"veritmo/internal/project/config"
)

// fillPictureModel gives a project that names no image model (defaults.model and defaults.model_set empty: the project of a song has none) the best one
// installed that fits the machine, with its sampler and steps when the project sets none; the resolution is the video's, so it is left alone. With no
// model installed it says so instead of leaving sd to fail on a flag with nothing after it.
func (h *Handler) fillPictureModel(cfg *config.Config, chosen *catalogEntry) []string {
	d := &cfg.Defaults
	e := chosen
	if e == nil {
		if d.Model != "" || d.ModelSet != nil {
			return nil
		}
		e = stillEntry(h.catalogNow(), h.machineNow())
	}
	if e == nil {
		return []string{"defaults.model was not set and no image model is installed that fits this machine: the pictures cannot be drawn until one is"}
	}
	picked := &config.Config{Defaults: config.Defaults{Sampler: config.DefaultSampler, Steps: config.DefaultSteps}}
	applyStyleEntryTo(picked, *e)
	d.Model, d.ModelSet = picked.Defaults.Model, picked.Defaults.ModelSet
	if d.Sampler == "" {
		d.Sampler = picked.Defaults.Sampler
	}
	// steps belong to the model: the one chosen on purpose brings its own, and the one the server picked fills them only when the project sets none
	if d.Steps <= 0 || chosen != nil {
		d.Steps = picked.Defaults.Steps
	}
	// the same shape as the notes of the engine's files: the field and the path it was given, which is what the project says now and can be changed to
	how := "was not set"
	if chosen != nil {
		how = "is the image_model you chose"
	}
	if d.ModelSet != nil {
		return []string{"defaults.model_set.diffusion_model " + how + ": " + d.ModelSet.DiffusionModel}
	}
	return []string{"defaults.model " + how + ": " + d.Model}
}

// FillEngine completes, in cfg, the model files of the animation engine it names (LTX 2.3 or MiniMax H3) that it leaves empty, with the files of the
// installed entry of the catalog, an image model (and its sampler and steps) when the project names none, and an empty output.file of a video project with out/<name>.mp4. Anything the project already says stays as
// it is. It answers one note for each thing it filled, and an error when the engine needs files that are not installed (naming the engine, not
// the fields), so the person is not left with five lines about missing paths. An engine it does not know, or a project with no animation, is
// left alone: the validation of the project says what is missing.
func (h *Handler) FillEngine(cfg *config.Config, name string) ([]string, error) {
	return h.FillEngineWith(cfg, name, "")
}

// FillEngineWith is FillEngine with the image model the request chose: the id of an installed model of the catalog (the `image_models` of the answer of
// the song project), which the project is drawn with instead of the one it names or the one the server would pick. An id that cannot be used is an error
// that says why, and nothing is changed.
func (h *Handler) FillEngineWith(cfg *config.Config, name, imageModel string) ([]string, error) {
	var chosen *catalogEntry
	if imageModel != "" {
		e, err := h.imageChoiceByID(imageModel)
		if err != nil {
			return nil, err
		}
		chosen = &e
	}
	var notes []string
	if cfg.Output.Mode == config.ModeVideo && cfg.Output.File == "" {
		file := "out/" + name + ".mp4"
		cfg.Output.File = file
		notes = append(notes, "output.file was not set: "+file)
	}
	notes = append(notes, h.fillPictureModel(cfg, chosen)...)
	more, err := h.fillAnimateFiles(cfg)
	return append(notes, more...), err
}

// UseAnimationEngine makes engine (the ltx-2.3 or minimax-h3 of config) the animation of cfg. A project that already animates with it keeps every setting; one
// that animates with another engine, or not at all, gets a block of the engine alone, because the model files, LoRAs and variant of one engine mean nothing to
// another (FillEngineWith then completes its files, and says by its name when it is not installed). It does not check that the engine is installed.
func UseAnimationEngine(cfg *config.Config, engine string) {
	if a := cfg.Defaults.Animate; a != nil && a.Engine == engine {
		return
	}
	cfg.Defaults.Animate = &config.Animate{Engine: engine}
}

// fillAnimateFiles completes the files of the animation engine cfg names (see FillEngine).
func (h *Handler) fillAnimateFiles(cfg *config.Config) ([]string, error) {
	var notes []string
	a := cfg.Defaults.Animate
	if a == nil {
		return notes, nil
	}
	var entry *catalogEntry
	var roles []struct {
		field *string
		role  string
		name  string
	}
	cat := h.catalogNow()
	switch {
	case a.IsLTX():
		entry = ltxEntryOf(cat)
		roles = []struct {
			field *string
			role  string
			name  string
		}{
			{&a.DiffusionModel, "model", "diffusion_model"}, {&a.LLM, "text_encoder", "llm"}, {&a.VAE, "vae", "vae"},
			{&a.AudioVAE, "audio_vae", "audio_vae"}, {&a.Connectors, "connectors", "connectors"},
		}
	case a.IsMiniMaxH3():
		entry = miniMaxEntryOf(cat)
		roles = []struct {
			field *string
			role  string
			name  string
		}{
			{&a.DiffusionModel, "model", "diffusion_model"}, {&a.LLM, "text_encoder", "llm"}, {&a.VAE, "vae", "vae"}, {&a.AudioVAE, "audio_vae", "audio_vae"},
		}
	default:
		return notes, nil
	}
	missing := false
	for _, r := range roles {
		if *r.field == "" {
			missing = true
		}
	}
	if !missing {
		return notes, nil
	}
	if entry == nil || !entry.Installed {
		return notes, reason.Missing(a.Engine, "model", "", fmt.Errorf("the animation engine %s has files the project does not name and it is not installed on this machine: install it, or name its files in defaults.animate", a.Engine))
	}
	for _, r := range roles {
		if *r.field != "" {
			continue
		}
		if f := fileOf(*entry, r.role); f != "" {
			*r.field = "models/video/" + f
			notes = append(notes, fmt.Sprintf("defaults.animate.%s was not set: %s", r.name, *r.field))
		}
	}
	return notes, nil
}
