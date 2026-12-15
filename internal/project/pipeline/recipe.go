package pipeline

// recipe.go: the recipe every PNG and MP4 of a run carries (change embed-generation-recipe, Phase 1). The pictures a run draws, the clips it animates and
// the final video are stamped after they are made, with the resolved settings the cache keys are built from, so a file says how to make it again. A stamp
// that cannot be written only warns: it is metadata, never a reason to stop a run.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/edition"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/config"
	"veritmo/internal/project/recipe"
)

// stampRecipes says whether a run writes the recipe in its files. It is on; the tests that follow the exact sequence of programs a run calls turn it off
// (main_test.go) and the tests of the recipe turn it on.
var stampRecipes = true

// metadataLevel is how much a project's files carry: its own `metadata`, else the server's setting.
func metadataLevel(cfg *config.Config) string {
	if cfg.Metadata != "" {
		return cfg.Metadata
	}
	return settings.MetadataLevel()
}

// recipeBase is the recipe with what every file of the project has in common.
func recipeBase(cfg *config.Config, kind string, scene *config.Scene) *recipe.Recipe {
	r := &recipe.Recipe{
		V: recipe.Version, Veritmo: edition.Version, Mode: string(cfg.Output.Mode), Kind: kind,
		Project: &recipe.Project{Name: cfg.Project},
		Adult:   cfg.Adult != nil && *cfg.Adult,
	}
	if scene != nil {
		r.Project.Scene = scene.ID
	}
	return r
}

// withFiles records the files a recipe names, with their SHA-256 and licences when the server knows them (see recipe.ModelInfo).
func withFiles(r *recipe.Recipe, files ...recipe.File) {
	seen := map[string]bool{}
	for _, f := range files {
		f.File = filepath.Base(strings.TrimSpace(f.File))
		if f.File == "" || f.File == "." || seen[f.File] {
			continue
		}
		seen[f.File] = true
		if recipe.ModelInfo != nil {
			if sha, lic := recipe.ModelInfo(f.File); sha != "" || lic != "" {
				f.SHA256 = sha
				if lic != "" {
					r.Licences = appendUnique(r.Licences, lic)
				}
			}
		}
		r.Files = append(r.Files, f)
	}
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// DatasetExporter writes a project's scenes as the dataset `veritmo export` writes (the tuples as JSON). It is set by the program that has the importer (the
// server package does): the pipeline cannot import it, the importer's tests import the pipeline. Without it a file carries no dataset layer.
var DatasetExporter func(cfg *config.Config) ([]byte, error)

// sceneDataset is the dataset entry of one scene, as `veritmo export` writes it (nil when the scene has none to give).
func sceneDataset(cfg *config.Config, scene config.Scene) json.RawMessage {
	one := *cfg
	one.Scenes = []config.Scene{scene}
	return datasetOf(&one)
}

// datasetOf is the dataset of a whole project, nil when it has none to give.
func datasetOf(cfg *config.Config) json.RawMessage {
	if DatasetExporter == nil {
		return nil
	}
	raw, err := DatasetExporter(cfg)
	if err != nil || len(raw) == 0 {
		return nil
	}
	return raw
}

// pictureRecipe is the recipe of the picture a scene is drawn as (the view of a retouch scene: what is drawn is the reference, redrawn).
func pictureRecipe(cfg *config.Config, scene config.Scene, base string) (*recipe.Recipe, string) {
	return pictureRecipeAt(cfg, scene, scene.ResolvedSeed(), 0, base)
}

// pictureRecipeAt is pictureRecipe for one variant of the picture (images mode draws several, each with its seed).
func pictureRecipeAt(cfg *config.Config, scene config.Scene, seed int64, variant int, base string) (*recipe.Recipe, string) {
	drawCfg, drawn := cfg.RetouchView(scene)
	p, perr := SceneImageParamsAt(drawCfg, drawn, seed, variant, base)
	if perr != nil { // an input that cannot be read: the settings without its hash
		p = SceneImageParams(drawCfg, drawn, seed, variant)
	}
	r := recipeBase(cfg, "picture", &scene)
	r.Engine = "sd"
	if p.Ideogram {
		r.Engine = "sd-ideogram"
	}
	r.Settings = map[string]any{"image": toMap(p)}
	model := p.Model
	if p.DiffusionModel != "" {
		model = p.DiffusionModel
	}
	if model != "" {
		r.Model = &recipe.File{File: filepath.Base(model), Role: "diffusion_model"}
	}
	withFiles(r, recipe.File{File: p.Model, Role: "checkpoint"}, recipe.File{File: p.DiffusionModel, Role: "diffusion_model"}, recipe.File{File: p.LLM, Role: "text_encoder"},
		recipe.File{File: p.VAE, Role: "vae"}, recipe.File{File: p.EditClipL, Role: "text_encoder"}, recipe.File{File: p.EditT5XXL, Role: "text_encoder"}, recipe.File{File: p.EditLLMVision, Role: "vision"})
	for _, l := range cfg.Defaults.PictureLoRAs(drawn) {
		r.LoRAs = append(r.LoRAs, recipe.LoRA{File: filepath.Base(l.File), Weight: l.Strength(), Trigger: l.Trigger})
		withFiles(r, recipe.File{File: l.File, Role: "lora"})
	}
	if p.InitImage != "" {
		r.References = append(r.References, recipe.Reference{Role: "init_image", SHA256: p.InitImage, Kind: "picture"})
	}
	for _, h := range strings.Split(p.RefImages, ",") {
		if h = strings.TrimSpace(h); h != "" {
			r.References = append(r.References, recipe.Reference{Role: "reference", SHA256: h, Kind: "picture"})
		}
	}
	recipe.Redact1(r)
	return r, recipe.Redact(imageParameters(p))
}

// animationRecipe is the recipe of a scene's animated clip.
func animationRecipe(cfg *config.Config, scene config.Scene, base string) (*recipe.Recipe, string) {
	pic, _ := pictureRecipe(cfg, scene, base)
	a := SceneAnimateParams(cfg, scene, base)
	r := recipeBase(cfg, "clip", &scene)
	r.Engine = a.Engine
	if r.Engine == "" {
		r.Engine = config.EngineWan
	}
	r.Settings = map[string]any{"image": pic.Settings["image"], "animate": toMap(a)}
	if a.DiffusionModel != "" {
		r.Model = &recipe.File{File: filepath.Base(a.DiffusionModel), Role: "diffusion_model"}
	}
	r.Files = append([]recipe.File(nil), pic.Files...)
	r.Licences = append([]string(nil), pic.Licences...)
	r.LoRAs = pic.LoRAs
	withFiles(r, recipe.File{File: a.DiffusionModel, Role: "video_model"}, recipe.File{File: a.HighNoiseModel, Role: "video_model"}, recipe.File{File: a.T5XXL, Role: "text_encoder"},
		recipe.File{File: a.VAE, Role: "vae"}, recipe.File{File: a.AudioVAE, Role: "audio_vae"}, recipe.File{File: a.LLM, Role: "text_encoder"}, recipe.File{File: a.Connectors, Role: "connectors"},
		recipe.File{File: a.Checkpoint, Role: "checkpoint"}, recipe.File{File: a.MotionModule, Role: "motion_module"})
	if a.LoRA != "" {
		for _, l := range cfg.Defaults.Animate.ForScene(scene).LoRAList() {
			r.LoRAs = append(r.LoRAs, recipe.LoRA{File: filepath.Base(l.File), Weight: l.Strength(), Trigger: l.Trigger, Turbo: l.Turbo})
			withFiles(r, recipe.File{File: l.File, Role: "lora"})
		}
	}
	if a.EndImage != "" {
		r.References = append(r.References, recipe.Reference{Role: "end_image", SHA256: a.EndImage, Kind: "picture"})
	}
	for _, h := range a.References {
		r.References = append(r.References, recipe.Reference{Role: "reference", SHA256: h})
	}
	r.References = append(r.References, pic.References...)
	recipe.Redact1(r)
	return r, recipe.Redact(recipe.ParametersText(a.Prompt, "", a.Steps, "", a.CfgScale, a.Seed, a.Resolution, filepath.Base(a.DiffusionModel)))
}

// isGraphicScene says whether a scene is drawn by a page or by Blender, not by a picture model: a motion graphic, a part of the catalog, an overlay or a scene
// built in Blender.
func isGraphicScene(s config.Scene) bool {
	return s.IsMotionGraphic() || s.MotionPart != "" || s.Overlay != nil || s.IsBlender()
}

// graphicRecipe is the recipe of a clip a page or Blender draws (kind "graphic"). What makes it again is the scene itself, resolved: its description, the part
// and its parameters, the text, the timing and the Blender description; the pages are written again from it, or taken from the project's own folder.
func graphicRecipe(cfg *config.Config, scene config.Scene) *recipe.Recipe {
	r := recipeBase(cfg, "graphic", &scene)
	r.Engine = "motion"
	if scene.IsBlender() {
		r.Engine = "blender"
	}
	r.Settings = map[string]any{"scene": toMap(scene), "output": map[string]any{"resolution": cfg.Defaults.Resolution, "fps": cfg.Defaults.FPS}}
	recipe.Redact1(r)
	return r
}

func toMap(v any) map[string]any {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

// imageParameters is the A1111 / stable-diffusion.cpp text of a picture, for the tools that read it.
func imageParameters(p cache.ImageParams) string {
	model := p.Model
	if p.DiffusionModel != "" {
		model = p.DiffusionModel
	}
	return recipe.ParametersText(composeForParameters(p), p.NegativePrompt, p.Steps, p.Sampler, p.CfgScale, p.Seed, p.Resolution, filepath.Base(model))
}

func composeForParameters(p cache.ImageParams) string {
	return strings.TrimSpace(strings.Join(nonEmpty(p.SubjectPrompt, p.Prompt), ", "))
}

func nonEmpty(s ...string) []string {
	var out []string
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			out = append(out, strings.TrimSpace(x))
		}
	}
	return out
}

// absForRunner makes a path absolute for a command that runs through the pipeline's runner. That runner works inside the project's folder (dirRunner), and
// the project's folder is a relative path on a server that keeps its projects next to where it runs: a path that already starts with it, handed to ffmpeg,
// would be looked for inside the project again ("projects/x/projects/x/cache/...", no such file). Files read or written by this process need no change.
func absForRunner(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// stampPicture writes the recipe of a drawn picture in its PNG.
func stampPicture(emitter *events.Emitter, cfg *config.Config, scene config.Scene, base, pngPath string) {
	stampPictureAt(emitter, cfg, scene, scene.ResolvedSeed(), 0, base, pngPath)
}

// stampPictureAt is stampPicture for one variant, with its seed.
func stampPictureAt(emitter *events.Emitter, cfg *config.Config, scene config.Scene, seed int64, variant int, base, pngPath string) {
	if !stampRecipes {
		return
	}
	level := metadataLevel(cfg)
	rec, params := pictureRecipeAt(cfg, scene, seed, variant, base)
	if err := recipe.StampPNG(joinDir(base, pngPath), level, rec, params, sceneDataset(cfg, scene)); err != nil {
		emitter.Warn(scene.ID, fmt.Sprintf("the picture could not be given its recipe: %v", err))
	}
}

// stampClip writes the recipe of an animated clip (the engine's own file or the scene's clip) in its MP4.
func stampClip(ctx context.Context, r runner.CommandRunner, emitter *events.Emitter, cfg *config.Config, scene config.Scene, base, mp4Path string) {
	if !stampRecipes {
		return
	}
	level := metadataLevel(cfg)
	rec, params := recipeForScene(cfg, scene, base)
	if err := recipe.StampVideo(ctx, r, absForRunner(joinDir(base, mp4Path)), level, rec, params, sceneDataset(cfg, scene)); err != nil {
		emitter.Warn(scene.ID, fmt.Sprintf("the clip could not be given its recipe: %v", err))
	}
}

// recipeForScene is the recipe of the clip of a scene: an animated one carries the animation's, a still one the picture's with its clip settings.
func recipeForScene(cfg *config.Config, scene config.Scene, base string) (*recipe.Recipe, string) {
	if isGraphicScene(scene) {
		return graphicRecipe(cfg, scene), ""
	}
	if isAnimated(cfg, scene) {
		return animationRecipe(cfg, scene, base)
	}
	rec, params := pictureRecipe(cfg, scene, base)
	rec.Kind = "clip"
	c := SceneClipParams(cfg, scene, base)
	rec.Settings["clip"] = toMap(c)
	return rec, params
}

// stampFinalVideo writes in the final video the dataset of all its scenes and the recipes of its scenes as parts (design D5), unless that would be too big: then
// the parts are left out and the note says so.
func stampFinalVideo(ctx context.Context, r runner.CommandRunner, emitter *events.Emitter, cfg *config.Config, base, mp4Path string) {
	if !stampRecipes {
		return
	}
	level := metadataLevel(cfg)
	rec := recipeBase(cfg, "video", nil)
	rec.Engine = "veritmo"
	rec.Settings = map[string]any{"output": map[string]any{"resolution": cfg.Defaults.Resolution, "fps": cfg.Defaults.FPS, "scenes": len(cfg.Scenes)}}
	for _, s := range cfg.Scenes {
		if s.Clip != "" || s.Image != "" {
			continue // only what Veritmo made has a recipe of its own: a picture or a clip of the person's is theirs
		}
		sr, _ := recipeForScene(cfg, s, base)
		if raw, err := json.Marshal(sr); err == nil {
			rec.Parts = append(rec.Parts, raw)
		}
		if len(rec.Parts) >= recipe.MaxParts {
			break
		}
	}
	rec.OwnSong = ownSongOf(ctx, r, cfg, base)
	rec.OwnVideo = ownVideoOf(ctx, r, cfg, base)
	dataset := datasetOf(cfg)
	err := recipe.StampVideo(ctx, r, absForRunner(joinDir(base, mp4Path)), level, rec, "", dataset)
	if err != nil && len(rec.Parts) > 0 {
		// too big for a tag: keep the dataset and the settings, and say that the parts were left out
		rec.Parts = nil
		rec.Note = "the recipes of the parts were too big to carry; the dataset has all the scenes"
		err = recipe.StampVideo(ctx, r, absForRunner(joinDir(base, mp4Path)), level, rec, "", dataset)
	}
	if err != nil {
		emitter.Warn("_global", fmt.Sprintf("the video could not be given its recipe: %v", err))
	}
}

// ownVideoOf names the person's own video of a lyric video in its recipe (`own_video` of the project): the title of the song, the hash of the file kept in the
// project's sources and its length, never the video. Nil when the project has none or the file cannot be read.
func ownVideoOf(ctx context.Context, r runner.CommandRunner, cfg *config.Config, base string) *recipe.OwnVideo {
	if cfg.OwnVideo == "" {
		return nil
	}
	file := filepath.Join(base, config.SourcesSubdir, cfg.OwnVideo)
	sum, err := cache.FileSHA256(file)
	if err != nil {
		return nil
	}
	o := &recipe.OwnVideo{Title: cfg.OwnSong, SHA256: sum}
	if d, err := probe.Duration(ctx, r, absForRunner(file)); err == nil && d > 0 {
		o.Seconds = math.Round(d.Seconds()*1000) / 1000
	}
	return o
}

// ownSongOf names the song of the project in its recipe when it is one the person brought (`own_song` of the project): the title, the hash of its audio and
// its length, never the audio. The song is the soundtrack of the project (bgm.file) or the one its motion scenes follow (defaults.motion.song). Nil when the
// project has none or the file cannot be read.
func ownSongOf(ctx context.Context, r runner.CommandRunner, cfg *config.Config, base string) *recipe.OwnSong {
	if cfg.OwnSong == "" {
		return nil
	}
	name := ""
	switch {
	case cfg.BGM != nil && cfg.BGM.File != "":
		name = cfg.BGM.File
	case cfg.Defaults.Motion != nil && cfg.Defaults.Motion.Song != "":
		name = cfg.Defaults.Motion.Song
	}
	if name == "" {
		return nil
	}
	file := filepath.Join(base, config.SourcesSubdir, name)
	sum, err := cache.FileSHA256(file)
	if err != nil {
		return nil
	}
	o := &recipe.OwnSong{Title: cfg.OwnSong, SHA256: sum}
	if d, err := probe.Duration(ctx, r, absForRunner(file)); err == nil && d > 0 {
		o.Seconds = math.Round(d.Seconds()*1000) / 1000
	}
	return o
}
