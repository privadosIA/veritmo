package videoedit

// recipe.go: the recipe the video a tool made carries (change embed-generation-recipe, Phase 1): which tool, its settings and the video it started from.
// A failure to write it only warns; it never fails the edit.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/edition"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/recipe"
)

// maxHashedSource is the biggest source video whose content hash goes in the recipe: hashing a huge file would take longer than some edits.
const maxHashedSource = 256 << 20

// withRecipes wraps the code of every tool registered so far so that the MP4 it makes carries its recipe.
func (c *Catalog) withRecipes() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, impl := range c.impls {
		id, run := id, impl.Run
		impl.Run = func(ctx context.Context, job Job) (Result, error) {
			res, err := run(ctx, job)
			if err == nil && res.File != "" && recipeContainer(res.File) {
				c.stampResult(ctx, id, job, res)
			}
			return res, err
		}
		c.impls[id] = impl
	}
}

// recipeContainer says whether the video a tool made is in a container that keeps a recipe in its tags.
func recipeContainer(file string) bool {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".mp4", ".mov", ".webm", ".mkv":
		return true
	}
	return false
}

// maxPartBytes bounds the recipe of the source video that goes into the one of the result as a part (design D5): a bigger one is left out and named by its hash.
const maxPartBytes = 256 << 10

func (c *Catalog) stampResult(ctx context.Context, tool string, job Job, res Result) {
	warn := job.Warn
	if warn == nil {
		warn = func(string) {}
	}
	r := &recipe.Recipe{
		V: recipe.Version, Veritmo: edition.Version, Mode: "video-edit", Kind: "video", Engine: res.Engine,
		Settings: map[string]any{"tool": tool, "settings": job.Settings, "motion": job.Motion, "width": res.Width, "height": res.Height, "fps": res.FPS},
	}
	if job.Video != "" {
		if sum := sourceHash(job.Video); sum != "" {
			r.References = append(r.References, recipe.Reference{Role: "source", SHA256: sum, Kind: "video"})
		}
		// the recipe of the video it started from is a part of this one's: the edit's own settings say what was done to it
		if b, err := recipe.ReadVideo(ctx, runner.NewExecRunner(), job.Video); err == nil && b.Recipe != "" {
			if len(b.Recipe) <= maxPartBytes && json.Valid([]byte(b.Recipe)) {
				r.Parts = append(r.Parts, json.RawMessage(b.Recipe))
			} else {
				r.Note = "the recipe of the source video was too big to carry; it is named by its hash in references"
			}
		}
	}
	if res.ExtendedTimes > 0 {
		r.Settings["extended"] = res.ExtendedTimes // how many times it has been extended (the limit on extending reads it back)
	}
	params := ""
	if p, ok := job.Settings["prompt"].(string); ok && p != "" {
		params = recipe.ParametersText(p, "", 0, "", 0, 0, fmt.Sprintf("%dx%d", res.Width, res.Height), "")
	}
	level := settings.MetadataLevel()
	if err := recipe.StampFile(ctx, runner.NewExecRunner(), filepath.Join(job.OutDir, res.File), level, r, params, nil); err != nil {
		warn(fmt.Sprintf("the video could not be given its recipe: %v", err))
	}
}

// extendedByRecipe is the number of extensions the recipe in a file's tags says (0 when there is none).
func extendedByRecipe(tags map[string]string) int {
	b := recipe.BlobFromTags(tags)
	if b.Recipe == "" {
		return 0
	}
	r, err := recipe.Parse(b.Recipe)
	if err != nil {
		return 0
	}
	switch n := r.Settings["extended"].(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

func sourceHash(path string) string {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Size() > maxHashedSource {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
