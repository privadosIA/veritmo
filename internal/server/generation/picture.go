package generation

// picture.go: one picture made from a prompt with the best image model installed on this machine, for what needs a picture before it can do its
// work and has no project to take the model from (the generation of a 3D model, spec model-generation).

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/reason"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/sched"
	"veritmo/internal/project/config"
	"veritmo/internal/server/modelcat"
	"veritmo/internal/server/workspace"
	"veritmo/internal/video/assemble"
	"veritmo/internal/video/render"
)

// PictureMaker returns a function that makes a square picture of a prompt and gives it as PNG bytes. The model is the one the planner would make the
// first picture of a video with (photo, else general, else anime; the best ranked that is installed in modelsRoot/models and fits the biggest card);
// the prompt is used as it comes (the caller completes it) with the negative prompt asked. The same prompt gives the same picture. sd is run by r in
// the working folder, where models/ is, on the card with most free memory.
func PictureMaker(r runner.CommandRunner, cat []modelcat.Entry, modelsRoot string, gpus []workspace.GPUStatus, ramBytes int64, negative string) func(ctx context.Context, prompt string) ([]byte, error) {
	return func(ctx context.Context, prompt string) ([]byte, error) {
		return drawPicture(ctx, r, cat, modelsRoot, gpus, ramBytes, negative, prompt, int64(crc32.ChecksumIEEE([]byte(prompt))))
	}
}

// drawPicture makes the picture of PictureMaker with the seed given.
func drawPicture(ctx context.Context, r runner.CommandRunner, cat []modelcat.Entry, modelsRoot string, gpus []workspace.GPUStatus, ramBytes int64, negative, prompt string, seed int64) ([]byte, error) {
	m := MachineOf(gpus, ramBytes)
	installed := make([]catalogEntry, 0, len(cat))
	for _, e := range cat {
		e.Installed = len(e.Files) > 0 && filesExist(filepath.Join(modelsRoot, "models"), e)
		installed = append(installed, e)
	}
	defaults, _, err := pictureEntryDefaults(installed, m)
	if err != nil {
		return nil, err
	}
	return drawWith(ctx, r, gpus, negative, prompt, seed, defaults)
}

// drawWith runs the image model of the defaults once on the card with most free memory and gives the PNG.
func drawWith(ctx context.Context, r runner.CommandRunner, gpus []workspace.GPUStatus, negative, prompt string, seed int64, defaults config.Defaults) ([]byte, error) {
	dir, err := os.MkdirTemp("", "vt-picture-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "picture.png")
	var env []string
	if len(gpus) > 0 {
		best := gpus[0]
		for _, g := range gpus[1:] {
			if g.FreeVRAMMB > best.FreeVRAMMB {
				best = g
			}
		}
		env = append(env, "CUDA_VISIBLE_DEVICES="+strconv.Itoa(best.Index))
	}
	scene := config.Scene{ID: "picture", Prompt: prompt, NegativePrompt: negative}
	if _, err := render.RunVariant(ctx, r, scene, defaults, 0, seed, out, env, agegate.Cleared{}); err != nil {
		return nil, err
	}
	agegate.Current().Produced(agegate.Cleared{}, out) // drawn from text
	return os.ReadFile(out)
}

// MakePicture draws a picture of a prompt with the best image model installed now, as PictureMaker does but with the seed the caller gives, so that asking
// again with another seed gives another picture (the reference pictures of a videoclip's cast: look, regenerate, approve).
func (h *Handler) MakePicture(ctx context.Context, prompt, negative string, seed int64) ([]byte, error) {
	data, _, err := h.MakePictureWith(ctx, prompt, negative, seed, "")
	return data, err
}

// PictureModelError is a model asked for by id that cannot draw a picture from a prompt now (it is not an image model of this server, it is not
// installed, its licence is not accepted, it does not fit the machine, its build of sd is missing), in words a person can read.
type PictureModelError struct{ Reason string }

func (e *PictureModelError) Error() string { return e.Reason }

// MakePictureWith draws a picture of a prompt with the image model of the catalog entry model (an id of image_models in GET /api/generation/options), or
// with the best one installed now when model is empty, and gives the PNG and the id of the entry that drew it. A model that cannot draw now is a
// *PictureModelError, before anything is drawn.
func (h *Handler) MakePictureWith(ctx context.Context, prompt, negative string, seed int64, model string) ([]byte, string, error) {
	gpus, _ := h.ws.QueryGPUs()
	var ram int64
	if total, _, err := sched.MemInfo(); err == nil {
		ram = total
	}
	var defaults config.Defaults
	var used string
	var err error
	if model == "" {
		// The default is what PictureMaker draws with: the installed state is read from the files of the models folder.
		cat := h.host.Catalog()
		installed := make([]catalogEntry, 0, len(cat))
		for _, e := range cat {
			e.Installed = len(e.Files) > 0 && filesExist(filepath.Join(h.host.AssetsRoot(), "models"), e)
			installed = append(installed, e)
		}
		defaults, used, err = pictureEntryDefaults(installed, MachineOf(gpus, ram))
	} else {
		defaults, used, err = pictureModelDefaults(h.catalogNow(), h.machineNow(), model)
	}
	if err != nil {
		return nil, "", err
	}
	data, err := drawWith(ctx, h.host.Runner(), gpus, negative, prompt, seed, defaults)
	return data, used, err
}

// RetouchDefaults is the editing model a project takes to redraw reference pictures (defaults.retouch): the best of the models of the Retouch family that
// is installed and fits this machine, the same the image-edit API defaults to.
func (h *Handler) RetouchDefaults() (*config.Retouch, error) {
	return h.retouchOf(h.catalogNow(), h.machineNow())
}

// The engines a client may ask for by name (RetouchEngine); "" is the default, RetouchDefaults.
const (
	RetouchEngineIdeogram = "ideogram"
	// RetouchEngineKontext is the best of FLUX.1 Kontext and Qwen-Image-Edit, never Ideogram: the one a video that refreshes its chained clips with the
	// reference (continuity continuous) needs, because the refresh is worse with Ideogram (measured 2026-12-11, see the CHANGELOG).
	RetouchEngineKontext = "kontext"
)

// RetouchEngine is the editing model of the engine a client asked for by name: "" the default (RetouchDefaults: Ideogram 4.6 when it is ready, else
// the best of the other two), "ideogram" Ideogram 4.6 (several references), which must be installed, built, fit this machine and have its non-commercial
// licence accepted (the answer says which is missing), or "kontext" the best of FLUX.1 Kontext and Qwen-Image-Edit.
func (h *Handler) RetouchEngine(engine string) (*config.Retouch, error) {
	switch engine {
	case "":
		return h.RetouchDefaults()
	case RetouchEngineIdeogram:
		return h.ideogramRetouch(h.catalogNow(), h.machineNow())
	case RetouchEngineKontext:
		return h.retouchOfFamily(h.catalogNow(), h.machineNow(), true)
	}
	return nil, fmt.Errorf("retouch_engine %q is not one of: (empty), %s, %s", engine, RetouchEngineIdeogram, RetouchEngineKontext)
}

// ideogramRetouch is the editing model of the first Ideogram entry that is installed, fits this machine and has its licence accepted (the catalog lists Q4
// first, which is as good in the measured test and smaller), or the reason the first one cannot be used.
func (h *Handler) ideogramRetouch(cat []catalogEntry, m planMachine) (*config.Retouch, error) {
	var first error
	for _, e := range cat {
		if e.Family != "ideogram4" {
			continue
		}
		var err error
		switch {
		case !e.Installed:
			err = reason.Missing(e.Name, "model", "", fmt.Errorf("%s is not installed: add it in Models (it asks for the acceptance of its non-commercial licence first)", e.Name))
		case !fitsMachine(e, m) && !fitsLowMode(e, m):
			err = errors.New(needsText(e, m))
		case m.NoIdeogram:
			err = fmt.Errorf("%s needs the second build of sd (%s): %s", e.Name, render.IdeogramBinary, ideogramBuildHint)
		case awaitsAcceptance(e):
			err = fmt.Errorf("the licence of %s (%s) has not been accepted on this server: it is for non-commercial use, and it is accepted once with accept_licence when the model is downloaded", e.Name, e.License)
		}
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		steps := 0
		if e.Preset != nil {
			steps = e.Preset.Steps
		}
		return &config.Retouch{ModelSet: editModelSet(e), Steps: steps}, nil
	}
	if first != nil {
		return nil, first
	}
	return nil, fmt.Errorf("Ideogram 4.6 is not in the catalog of this server")
}

// retouchOf is RetouchDefaults over a catalog and a machine.
func (h *Handler) retouchOf(cat []catalogEntry, m planMachine) (*config.Retouch, error) {
	return h.retouchOfFamily(cat, m, false)
}

// retouchOfFamily is retouchOf, leaving Ideogram out when noIdeogram is set.
func (h *Handler) retouchOfFamily(cat []catalogEntry, m planMachine, noIdeogram bool) (*config.Retouch, error) {
	for _, mv := range buildImageModels(cat, m) {
		if mv.Kind != editKindInstruction || !mv.Available {
			continue
		}
		for _, e := range cat {
			if e.ID != mv.ID || awaitsAcceptance(e) || (noIdeogram && e.Family == "ideogram4") {
				continue
			}
			ms := editModelSet(e)
			steps := 0
			if e.Preset != nil {
				steps = e.Preset.Steps
			}
			return &config.Retouch{ModelSet: ms, Steps: steps}, nil
		}
	}
	return nil, fmt.Errorf("no editing model is installed that fits this machine: add FLUX.1 Kontext or Qwen-Image-Edit in Models")
}

// editModelSet is the model set of an editing catalog entry, by its family: Ideogram (its own text encoder and no CFG), Qwen-Image-Edit (an LLM with its
// vision projector) or FLUX.1 Kontext (CLIP-L and T5-XXL). The files are in the models folder of the project.
func editModelSet(e catalogEntry) config.ModelSet {
	file := func(role string) string { return "models/" + fileOf(e, role) }
	ms := config.ModelSet{Edit: true, DiffusionModel: file("model"), VAE: file("vae")}
	if e.Preset != nil {
		ms.CfgScale = e.Preset.CfgScale
	}
	switch {
	case e.Family == "ideogram4":
		ms.Ideogram, ms.LLM = true, file("llm")
	case hasRole(e, "llm_vision"):
		ms.LLM, ms.LLMVision = file("llm"), file("llm_vision")
	default:
		ms.ClipL, ms.T5XXL = file("clip_l"), file("t5xxl")
	}
	return ms
}

// pictureDefaults are the settings (model, size, sampler, steps) to draw a square picture with the best image model of the installed entries that fits the
// machine: the one the planner would make the first picture of a video with.
func pictureDefaults(installed []catalogEntry, m planMachine) (config.Defaults, error) {
	d, _, err := pictureEntryDefaults(installed, m)
	return d, err
}

// pictureEntryDefaults is pictureDefaults and the id of the entry it took.
func pictureEntryDefaults(installed []catalogEntry, m planMachine) (config.Defaults, string, error) {
	still := stillEntry(installed, m)
	if still == nil {
		return config.Defaults{}, "", fmt.Errorf("no image model is installed that fits this machine")
	}
	cfg := &config.Config{Defaults: config.Defaults{Sampler: "euler", Resolution: "1024x1024", Steps: 20}}
	applyStyleEntryTo(cfg, *still)
	cfg.Defaults.Resolution = squareFor(cfg.Defaults.Resolution, still, m)
	return cfg.Defaults, still.ID, nil
}

// squareFor is the square of the pixels of a resolution, no bigger than the card of m can draw with the entry.
func squareFor(res string, e *catalogEntry, m planMachine) string {
	res = shapeRes(res, 1, 1, 1, 64)
	if mp := maxPicturePixels(e, m); mp > 0 {
		res = fitRes(res, mp)
	}
	return res
}

// pictureModelDefaults are the settings to draw a picture from a prompt with the catalog entry id, or a *PictureModelError saying why it cannot be
// done now. Every image model of the options draws from a prompt alone (measured on all three editing models, CHANGELOG): an editing model simply is not
// given a picture to edit. Ideogram's chat wrapper (the edit instruction) is for editing and is left out.
func pictureModelDefaults(cat []catalogEntry, m planMachine, id string) (config.Defaults, string, error) {
	var view *imageModelView
	views := buildImageModels(cat, m)
	for i := range views {
		if views[i].ID == id {
			view = &views[i]
			break
		}
	}
	if view == nil {
		return config.Defaults{}, "", &PictureModelError{fmt.Sprintf("%q is not an image model of this server: the ids are the image_models of GET /api/generation/options", id)}
	}
	if !view.TextToImage {
		return config.Defaults{}, "", &PictureModelError{view.Name + " cannot draw a picture from a text alone"}
	}
	if !view.Available {
		return config.Defaults{}, "", &PictureModelError{view.Reason}
	}
	var e *catalogEntry
	for i := range cat {
		if cat[i].ID == id {
			e = &cat[i]
			break
		}
	}
	if e == nil {
		return config.Defaults{}, "", &PictureModelError{fmt.Sprintf("%q is not in the catalog of this server", id)}
	}
	cfg := &config.Config{Defaults: config.Defaults{Sampler: "euler", Resolution: "1024x1024", Steps: 20}}
	if e.Edit {
		ms := editModelSet(*e)
		if e.Family == "ideogram4" {
			ms.Edit = false
		}
		cfg.Defaults.ModelSet = &ms
		if e.Preset != nil {
			if e.Preset.Steps > 0 {
				cfg.Defaults.Steps = e.Preset.Steps
			}
			if e.Preset.Resolution != "" {
				cfg.Defaults.Resolution = e.Preset.Resolution
			}
		}
	} else {
		applyStyleEntryTo(cfg, *e)
	}
	cfg.Defaults.Resolution = squareFor(cfg.Defaults.Resolution, e, m)
	return cfg.Defaults, e.ID, nil
}

// PictureDefaults are the image settings a project takes to draw the pictures of its prompts with the best image model installed now (the 3D model
// generation API makes its projects with them).
func (h *Handler) PictureDefaults() (config.Defaults, error) {
	return pictureDefaults(h.catalogNow(), h.machineNow())
}

// filesExist says whether every file of an entry is in the folder.
func filesExist(dir string, e catalogEntry) bool {
	for _, f := range e.Files {
		if fi, err := os.Stat(filepath.Join(dir, f.Name)); err != nil || !fi.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// RedrawPicture redraws a reference picture as the instruction says with the editing model of the engine (see RetouchEngine; "" the default), one picture with the
// seed given: the same picture, instruction and seed give the same result. It runs sd once on the card with most free memory, as MakePictureWith does, and
// gives the PNG. It is what the costumes of a story's cast are made with (the member's reference, redrawn in other clothes).
func (h *Handler) RedrawPicture(ctx context.Context, reference []byte, instruction string, seed int64, engine string) ([]byte, error) {
	retouch, err := h.RetouchEngine(engine)
	if err != nil {
		return nil, err
	}
	if retouch == nil {
		return nil, fmt.Errorf("no editing model is installed to redraw a picture")
	}
	dir, err := os.MkdirTemp("", "vt-redraw-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "reference.png")
	if err := os.WriteFile(in, reference, 0o644); err != nil {
		return nil, err
	}
	res := *retouch
	if res.Resolution == "" {
		res.Resolution = "1024x1024"
	}
	cfg := &config.Config{Defaults: config.Defaults{Sampler: "euler", FPS: 30, Resolution: res.Resolution, Steps: 20, Retouch: &res}}
	// the scene has an id of its own: the picture to edit is fitted where sd reads it (cache/scene_<id>.init.png, as a run of the pipeline does), and removed after
	id := fmt.Sprintf("redraw-%d-%d", os.Getpid(), time.Now().UnixNano())
	// The reference may be a picture of the person: it is looked at before it is redrawn.
	cleared, err := agegate.Current().Files(ctx, in)
	if err != nil {
		return nil, err
	}
	view, scene := cfg.RetouchView(config.Scene{ID: id, Speed: 1, Prompt: instruction, Retouch: in})
	w, hgt, err := render.ParseResolution(view.Defaults.Resolution)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cache.Dir, 0o755); err != nil {
		return nil, err
	}
	init := cache.InitImagePath(id)
	defer os.Remove(init)
	args := assemble.BuildFitImageArgs(in, w, hgt, init)
	if ms := view.Defaults.ModelSet; ms != nil && ms.Edit && ms.Ideogram { // an Ideogram editing model looks at the picture whole (see the pipeline's fitInitImage)
		args = assemble.BuildFitReferenceArgs(in, max(w, hgt), init)
	}
	if _, err := h.host.Runner().Run(ctx, "ffmpeg", args); err != nil {
		return nil, fmt.Errorf("cannot fit the reference picture: %w", err)
	}
	gpus, _ := h.ws.QueryGPUs()
	return redrawWith(ctx, h.host.Runner(), gpus, scene, view.Defaults, seed, cleared)
}

// redrawWith runs the scene (a retouch view) once on the card with most free memory and gives the PNG.
func redrawWith(ctx context.Context, r runner.CommandRunner, gpus []workspace.GPUStatus, scene config.Scene, defaults config.Defaults, seed int64, cleared agegate.Cleared) ([]byte, error) {
	dir, err := os.MkdirTemp("", "vt-redraw-out-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "picture.png")
	var env []string
	if len(gpus) > 0 {
		best := gpus[0]
		for _, g := range gpus[1:] {
			if g.FreeVRAMMB > best.FreeVRAMMB {
				best = g
			}
		}
		env = append(env, "CUDA_VISIBLE_DEVICES="+strconv.Itoa(best.Index))
	}
	if _, err := render.RunVariant(ctx, r, scene, defaults, 0, seed, out, env, cleared); err != nil {
		return nil, err
	}
	agegate.Current().Produced(cleared, out, render.Inputs(scene)...)
	return os.ReadFile(out)
}
