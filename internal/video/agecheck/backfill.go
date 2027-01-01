package agecheck

// backfill.go: what the projects of this installation had drawn from text before the gate existed is kept as Veritmo's own, once (task 1.4). Only the
// pictures a run left in out/ and cache/ are read, by their recipe: nothing a person uploads or imports is written there. A picture whose recipe names no
// input was drawn from text; one that names only pictures of that kind was drawn from them.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/store"
	"veritmo/internal/project/recipe"
)

// RegisterStore tells a registry what the gate keeps and, once, reads the pictures of the projects under projectsDir.
func RegisterStore(r *store.Registry, projectsDir string) {
	agegate.RegisterStore(r)
	r.AddImporter(backfill{projectsDir})
}

type backfill struct{ dir string }

func (backfill) Entity() string { return "age-gate/own-pictures" }

func (backfill) LegacyFiles() ([]store.LegacyFile, error) { return nil, nil }

func (b backfill) Import(ctx context.Context, tx *store.Store) (store.Report, error) {
	var report store.Report
	drawn, err := drawnPictures(ctx, b.dir)
	if err != nil {
		return report, err
	}
	now := time.Now().UTC()
	var rows []agegate.Row
	for sha := range fromText(drawn) {
		rows = append(rows, agegate.Row{SHA256: sha, Verdict: string(agegate.Own), At: now})
	}
	report.Created, report.Existing, err = store.InsertMissing(tx, rows)
	return report, err
}

// drawnPictures is every picture with a recipe in the out/ and cache/ of the projects, by its hash, with the hashes of what its recipe says it was drawn
// from.
func drawnPictures(ctx context.Context, projects string) (map[string][]string, error) {
	out := map[string][]string{}
	entries, err := os.ReadDir(projects)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, project := range entries {
		for _, sub := range []string{"out", "cache"} {
			// with a media directory, out/ and cache/ are links into it: a walk does not follow a link it starts at
			root, err := filepath.EvalSymlinks(filepath.Join(projects, project.Name(), sub))
			if err != nil {
				continue // a project with no such folder
			}
			err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if err != nil || !d.Type().IsRegular() || !strings.EqualFold(filepath.Ext(path), ".png") {
					return nil // what cannot be read is not kept, and is looked at when it is used
				}
				if refs, ok := recipeRefs(path); ok {
					if sha, err := agegate.SumFile(path); err == nil {
						out[sha] = refs
					}
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// recipeRefs reads what a picture says it was drawn from; false when it does not say it was drawn.
func recipeRefs(path string) ([]string, bool) {
	blob, err := recipe.ReadPNG(path)
	if err != nil || blob.Recipe == "" {
		return nil, false
	}
	var r recipe.Recipe
	if json.Unmarshal([]byte(blob.Recipe), &r) != nil || r.Kind != "picture" {
		return nil, false
	}
	var refs []string
	for _, ref := range r.References {
		refs = append(refs, ref.SHA256)
	}
	return refs, true
}

// fromText keeps the pictures whose inputs are none, or only pictures that are kept.
func fromText(drawn map[string][]string) map[string]bool {
	own := map[string]bool{}
	for again := true; again; {
		again = false
		for sha, refs := range drawn {
			if own[sha] {
				continue
			}
			all := true
			for _, ref := range refs {
				all = all && own[ref]
			}
			if all {
				own[sha], again = true, true
			}
		}
	}
	return own
}
