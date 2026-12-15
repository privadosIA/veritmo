package pipeline

// recipe_models3d.go: the recipe of a 3D model a run makes (change embed-generation-recipe, phase 2). The GLB carries, in `asset.extras.veritmo`, the picture
// it was made from (its prompt or its hash), the engine, the detail and the seed, so the model can be made again; the picture of a prompted entry has
// its own recipe in its PNG.

import (
	"context"
	"encoding/json"
	"fmt"

	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/project/recipe"
)

// modelRecipe is the recipe of one variant of a 3D model, from the line the run records for it. imageSHA is the hash of the picture the service was given.
func modelRecipe(cfg *config.Config, e config.ModelEntry, line export.Models3DEntry, imageSHA string) *recipe.Recipe {
	r := recipeBase(cfg, "model3d", nil)
	r.Project.Model = e.ID
	r.Engine = line.Engine
	s := map[string]any{
		"engine": line.Engine, "engine_version": line.EngineVersion, "detail": line.Detail, "seed": line.Seed, "variant": line.Variant,
		"triangles": line.Triangles,
	}
	if line.Prompt != "" {
		s["prompt"] = line.Prompt
	}
	// the entry as it makes this very model again: this variant's seed, the engine and the detail it was made at
	again := e
	seed := int(line.Seed)
	again.Seed, again.Variants, again.Engine, again.Detail = &seed, nil, line.Engine, line.Detail
	s["entry"] = toMap(again)
	r.Settings = map[string]any{"model3d": s}
	if imageSHA != "" {
		r.References = append(r.References, recipe.Reference{Role: "picture", SHA256: imageSHA, Kind: "picture"})
	}
	recipe.Redact1(r)
	return r
}

// modelDataset is the dataset entry of one entry of models, as `veritmo export` writes it.
func modelDataset(cfg *config.Config, e config.ModelEntry) json.RawMessage {
	one := *cfg
	one.Models = []config.ModelEntry{e}
	return datasetOf(&one)
}

// stampModel gives the GLB a run made its recipe. It runs before the model goes into the library, so the library keeps the model with it.
func stampModel(ctx context.Context, r runner.CommandRunner, emitter *events.Emitter, cfg *config.Config, e config.ModelEntry, line export.Models3DEntry, imageSHA, base string) {
	if !stampRecipes {
		return
	}
	if err := recipe.StampFile(ctx, r, joinDir(base, line.File), metadataLevel(cfg), modelRecipe(cfg, e, line, imageSHA), "", modelDataset(cfg, e)); err != nil {
		emitter.Warn(e.ID, fmt.Sprintf("the model could not be given its recipe: %v", err))
	}
}
