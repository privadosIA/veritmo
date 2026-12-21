package generation

// animation.go: the animation engine of a project that is imported. A dataset whose entries have `Motion:` makes scenes with `animate: true` and says nothing of
// the engine, and a ComfyUI workflow names the checkpoint it was made with but not the other files of the engine; both are completed here with what this machine has.

import (
	"fmt"
	"strings"

	"veritmo/internal/music/clipproject"
	"veritmo/internal/project/config"
)

// CompleteAnimation makes a project with animated scenes able to animate: with no engine named (nothing in defaults.animate, or only settings such as the
// resolution) it gets the engine the generation API would choose for this machine (`auto`) with its files; with an engine named (LTX 2.3 or MiniMax H3) the
// files the project leaves empty are filled from the installed entry. What the project names stays as it is. It answers a note for each field it wrote and, when
// the machine has no engine that fits, an error that names the engines to install. A project with no animated scene is left alone.
func (h *Handler) CompleteAnimation(cfg *config.Config) ([]string, error) {
	animated := false
	for _, s := range cfg.Scenes {
		if s.Animate {
			animated = true
			break
		}
	}
	if !animated {
		return nil, nil
	}
	a := cfg.Defaults.Animate
	if a != nil && (a.Engine != "" || a.DiffusionModel != "") {
		if a.Engine == "" { // a Wan model it names itself
			return nil, nil
		}
		return h.fillAnimateFiles(cfg)
	}
	cat, m := h.catalogNow(), h.machineNow()
	var ch *videoChoice
	choices := videoChoices(cat, m)
	for i := range choices {
		if choices[i].Available && choices[i].Entry != nil {
			ch = &choices[i]
			break
		}
	}
	if ch == nil {
		return nil, fmt.Errorf("the scenes animate (animate: true) and no animation engine is installed that fits this machine: install LTX 2.3, MiniMax H3 or Wan 2.2, or name the files in defaults.animate")
	}
	// the choice is planned as a request for a picture of its own, which gives the engine's block with its files, its resolution and its steps
	plan, err := planVideo("import", videoRequest{Option: ch.ID, Duration: defaultGenerationSeconds, AspectRatio: "16:9", Quality: "high", Picture: "picture.png"}, *ch, cat, m, "")
	if err != nil {
		return nil, fmt.Errorf("the animation engine %s cannot be set up: %w", ch.Name, err)
	}
	got := plan.Config.Defaults.Animate
	if a != nil { // what the project already says (the resolution, the frames) stays
		keep := *a
		if keep.Resolution == "" {
			keep.Resolution = got.Resolution
		}
		if keep.Frames == 0 {
			keep.Frames = got.Frames
		}
		if keep.FPS == 0 {
			keep.FPS = got.FPS
		}
		if keep.Steps == 0 {
			keep.Steps = got.Steps
		}
		if keep.CfgScale == nil {
			keep.CfgScale = got.CfgScale
		}
		keep.Engine, keep.DiffusionModel, keep.T5XXL, keep.VAE, keep.LLM, keep.AudioVAE, keep.Connectors = got.Engine, got.DiffusionModel, got.T5XXL, got.VAE, got.LLM, got.AudioVAE, got.Connectors
		keep.HighNoiseDiffusionModel, keep.LoRAs, keep.FirstFrame, keep.Checkpoint, keep.MotionModule = got.HighNoiseDiffusionModel, got.LoRAs, got.FirstFrame, got.Checkpoint, got.MotionModule
		got = &keep
	}
	cfg.Defaults.Animate = got
	notes := []string{fmt.Sprintf("defaults.animate.engine was not set: %s (%s, the animation engine this machine uses by default)", engineName(got.Engine), ch.Name)}
	for _, f := range []struct{ name, value string }{
		{"diffusion_model", got.DiffusionModel}, {"high_noise_diffusion_model", got.HighNoiseDiffusionModel}, {"t5xxl", got.T5XXL}, {"llm", got.LLM},
		{"vae", got.VAE}, {"audio_vae", got.AudioVAE}, {"connectors", got.Connectors}, {"motion_module", got.MotionModule}, {"checkpoint", got.Checkpoint},
	} {
		if f.value != "" {
			notes = append(notes, "defaults.animate."+f.name+" was not set: "+f.value)
		}
	}
	return notes, nil
}

// engineName is how a project says an engine; the Wan one is the empty name.
func engineName(e string) string {
	if strings.TrimSpace(e) == "" {
		return "wan"
	}
	return e
}

// CompleteRetouch gives a project whose scenes edit a picture (`retouch`: the first picture is a reference redrawn; `refresh`: the frame a clip goes on from is
// brought back to a reference) the editing model of this machine as defaults.retouch, when the project names none: FLUX.1 Kontext or Qwen-Image-Edit, never
// Ideogram (a refresh is worse with it). A scene that redraws its first picture makes the model draw larger than the video, as an editing model keeps a face
// better that way. What the project names stays. With no editing model installed it answers an error that says so.
func (h *Handler) CompleteRetouch(cfg *config.Config) ([]string, error) {
	redraws, needs := false, false
	for _, s := range cfg.Scenes {
		if s.Retouch != "" {
			redraws, needs = true, true
		}
		if s.Refresh != "" {
			needs = true
		}
	}
	if !needs || cfg.Defaults.Retouch != nil {
		return nil, nil
	}
	rt, err := h.RetouchEngine(RetouchEngineKontext)
	if err != nil {
		return nil, fmt.Errorf("the scenes edit a picture (Edit from, Refresh) and this machine has no editing model: %w", err)
	}
	r := *rt
	if redraws && r.Resolution == "" && cfg.Defaults.Resolution != "" {
		r.Resolution = clipproject.RetouchResolution(cfg.Defaults.Resolution)
	}
	cfg.Defaults.Retouch = &r
	return []string{"defaults.retouch was not set: the editing model of this machine (the scenes that edit a picture need one)"}, nil
}
