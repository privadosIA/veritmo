package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/recipe"
)

func recipePNG(t *testing.T, dir string, rec *recipe.Recipe) string {
	t.Helper()
	p := filepath.Join(dir, "p.png")
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec != nil {
		if err := recipe.StampPNG(p, recipe.LevelFull, rec, "a cat\nSteps: 8, Seed: 5", nil); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestImportOpensThePictureAndWritesWhatMakesItAgain(t *testing.T) {
	dir := t.TempDir()
	rec := &recipe.Recipe{V: recipe.Version, Kind: "picture", Mode: "images", Engine: "sd", Project: &recipe.Project{Name: "demo", Scene: "s1"},
		Settings: map[string]any{"image": map[string]any{"prompt": "a cat", "seed": 5, "model": "models/some.safetensors", "resolution": "512x512", "sampler": "euler", "steps": 8}},
		Files:    []recipe.File{{File: "some.safetensors", Role: "diffusion_model"}}}
	in := recipePNG(t, dir, rec)
	out := filepath.Join(dir, "again.yaml")
	var stdout, stderr bytes.Buffer
	if code := runImport([]string{in, "-o", out, "--models-dir", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(raw), "seed: 5") || !strings.Contains(string(raw), "a cat") {
		t.Fatalf("%v\n%s", err, raw)
	}
	if !strings.Contains(stdout.String(), "some.safetensors") || !strings.Contains(stdout.String(), "unknown") {
		t.Errorf("the description lacks the model:\n%s", stdout.String())
	}
	// It does not overwrite, and the dataset is the other thing it writes.
	if code := runImport([]string{in, "-o", out}, &stdout, &stderr); code == 0 {
		t.Error("it overwrote a file without --force-overwrite")
	}
	ds := filepath.Join(dir, "ds.json")
	if code := runImport([]string{in, "--as", "dataset", "-o", ds}, &stdout, &stderr); code != 0 {
		t.Fatalf("dataset: exit %d: %s", code, stderr.String())
	}
	if raw, _ := os.ReadFile(ds); !strings.Contains(string(raw), "a cat") {
		t.Errorf("dataset = %s", raw)
	}
	// A picture with no recipe says so and writes nothing.
	bare := recipePNG(t, t.TempDir(), nil)
	stderr.Reset()
	if code := runImport([]string{bare}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "no recipe") {
		t.Errorf("a picture with no recipe: %d %s", code, stderr.String())
	}
}

func TestStripTakesTheRecipeOutOfAPictureAndRefusesOtherFiles(t *testing.T) {
	dir := t.TempDir()
	rec := &recipe.Recipe{V: recipe.Version, Kind: "picture", Settings: map[string]any{"image": map[string]any{"prompt": "a cat"}}}
	p := recipePNG(t, dir, rec)
	raw, _ := os.ReadFile(p)
	if recipe.BlobFromPNG(raw).Recipe == "" {
		t.Fatal("the test picture has no recipe")
	}
	txt := filepath.Join(dir, "a.txt")
	_ = os.WriteFile(txt, []byte("x"), 0o644)
	var stdout, stderr bytes.Buffer
	if code := runStrip([]string{p, txt}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "carries no recipe") {
		t.Errorf("exit %d: %s", code, stderr.String())
	}
	raw, _ = os.ReadFile(p)
	if b := recipe.BlobFromPNG(raw); !b.Empty() {
		t.Errorf("the picture still has it: %+v", b)
	}
	if code := runStrip([]string{filepath.Join(dir, "missing.png")}, &stdout, &stderr); code != 1 {
		t.Errorf("a missing file: %d", code)
	}
	if code := runStrip(nil, &stdout, &stderr); code != 2 {
		t.Errorf("no file: %d", code)
	}
}
