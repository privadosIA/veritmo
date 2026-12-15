package recipe

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"veritmo/internal/platform/runner"
)

// ModelInfo is the hook the server sets to tell, for a model file (by base name), its SHA-256 and the id of the licence that needs an acceptance, when it knows
// them (the catalog does). A recipe made without it carries the names only.
var ModelInfo func(file string) (sha256, licence string)

// ParametersText is the A1111 / stable-diffusion.cpp text of a generation, the shape the other tools read:
//
//	prompt
//	Negative prompt: ...
//	Steps: 8, Sampler: euler, CFG scale: 1, Seed: 201, Size: 1024x576, Model: name
func ParametersText(prompt, negative string, steps int, sampler string, cfg float64, seed int64, size, model string) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(prompt))
	if strings.TrimSpace(negative) != "" {
		b.WriteString("\nNegative prompt: " + strings.Join(strings.Fields(negative), " "))
	}
	var kv []string
	if steps > 0 {
		kv = append(kv, "Steps: "+strconv.Itoa(steps))
	}
	if sampler != "" {
		kv = append(kv, "Sampler: "+sampler)
	}
	if cfg > 0 {
		kv = append(kv, "CFG scale: "+strconv.FormatFloat(cfg, 'g', -1, 64))
	}
	kv = append(kv, "Seed: "+strconv.FormatInt(seed, 10))
	if size != "" {
		kv = append(kv, "Size: "+size)
	}
	if model != "" && model != "." {
		kv = append(kv, "Model: "+model)
	}
	b.WriteString("\n" + strings.Join(kv, ", "))
	return b.String()
}

// StampPNG gives a PNG its layers at the level of privacy. The "parameters" the program that drew it wrote (stable-diffusion.cpp's) is kept when there is one.
// At the level "none" nothing is added and the generation text the drawing program wrote is taken out: "none" means the file says nothing about how it was made.
func StampPNG(path, level string, rec *Recipe, params string, dataset json.RawMessage) error {
	b, err := Build(level, rec, params, dataset)
	if err != nil {
		return err
	}
	if level == LevelNone {
		return StripPNGFile(path, false)
	}
	texts := b.Texts()
	if existing, err := ReadPNG(path); err == nil && existing.Parameters != "" {
		if level == LevelBasic || level == LevelDataset || level == LevelFull || level == "" {
			delete(texts, KeyParameters)
		}
	}
	return WritePNG(path, texts)
}

// StampVideo gives an MP4 its layers at the level of privacy; at "none" it takes out the generation text and the layers.
func StampVideo(ctx context.Context, r runner.CommandRunner, path, level string, rec *Recipe, params string, dataset json.RawMessage) error {
	b, err := Build(level, rec, params, dataset)
	if err != nil {
		return err
	}
	if level == LevelNone {
		return StripVideoFile(ctx, r, path, false)
	}
	if len(b.Texts()) == 0 {
		return fmt.Errorf("recipe: nothing to write")
	}
	return WriteVideo(ctx, r, path, b.Texts())
}
