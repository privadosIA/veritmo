package videoedit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/recipe"
)

// What a tool makes carries the recipe: the tool, its settings and the hash of the video it started from, and no path.
func TestWithRecipes_TheResultOfAToolCarriesItsRecipe(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "source.mp4")
	if out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=64x64:rate=10:duration=1", "-pix_fmt", "yuv420p", src).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	c := NewBareCatalog()
	c.Register("stub", Impl{Run: func(ctx context.Context, job Job) (Result, error) {
		data, err := os.ReadFile(job.Video)
		if err != nil {
			return Result{}, err
		}
		return Result{File: ResultName, Format: "mp4", Engine: "stub-engine", Width: 64, Height: 64}, os.WriteFile(filepath.Join(job.OutDir, ResultName), data, 0o644)
	}})
	c.withRecipes()
	impl, _ := c.ImplOf("stub")
	out := filepath.Join(dir, "out")
	_ = os.MkdirAll(out, 0o755)
	if _, err := impl.Run(context.Background(), Job{Dir: dir, OutDir: out, Video: src, Settings: map[string]any{"prompt": "and then it rains", "seconds": 2.0}, Warn: func(m string) { t.Log(m) }}); err != nil {
		t.Fatal(err)
	}
	blob, err := recipe.ReadVideo(context.Background(), runner.NewExecRunner(), filepath.Join(out, ResultName))
	if err != nil || blob.Recipe == "" {
		t.Fatalf("no recipe: %v %+v", err, blob)
	}
	r, err := recipe.Parse(blob.Recipe)
	if err != nil || r.Engine != "stub-engine" || len(r.References) != 1 || r.References[0].Role != "source" || r.References[0].SHA256 == "" {
		t.Fatalf("recipe = %+v (%v)", r, err)
	}
	if strings.Contains(blob.Recipe, dir) {
		t.Errorf("the recipe names a path: %s", blob.Recipe)
	}
}

// An edit of a video that has a recipe carries it as a part, and the count of extensions lives in the recipe (read back by Probe), not only in the comment.
func TestWithRecipes_TheSourceRecipeIsAPartAndTheExtensionsAreCounted(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "source.mp4")
	if out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=64x64:rate=10:duration=1", "-pix_fmt", "yuv420p", src).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	ctx := context.Background()
	if err := recipe.StampVideo(ctx, runner.NewExecRunner(), src, recipe.LevelFull, &recipe.Recipe{V: 1, Kind: "clip", Engine: "wan"}, "", nil); err != nil {
		t.Fatal(err)
	}
	c := NewBareCatalog()
	c.Register("stub", Impl{Run: func(ctx context.Context, job Job) (Result, error) {
		data, _ := os.ReadFile(job.Video)
		return Result{File: ResultName, Format: "mp4", Engine: "stub", Width: 64, Height: 64, ExtendedTimes: 2}, os.WriteFile(filepath.Join(job.OutDir, ResultName), data, 0o644)
	}})
	c.withRecipes()
	impl, _ := c.ImplOf("stub")
	out := filepath.Join(dir, "out")
	_ = os.MkdirAll(out, 0o755)
	if _, err := impl.Run(ctx, Job{Dir: dir, OutDir: out, Video: src, Settings: map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	result := filepath.Join(out, ResultName)
	blob, err := recipe.ReadVideo(ctx, runner.NewExecRunner(), result)
	if err != nil {
		t.Fatal(err)
	}
	r, err := recipe.Parse(blob.Recipe)
	if err != nil || len(r.Parts) != 1 || !strings.Contains(string(r.Parts[0]), `"wan"`) {
		t.Fatalf("recipe = %+v (%v)", r, err)
	}
	info, err := c.Probe(ctx, result)
	if err != nil || info.Extended != 2 || ExtendedTimes(info) != 2 {
		t.Fatalf("info = %+v (%v)", info, err)
	}
	// a file made before the recipe still counts by its comment
	if ExtendedTimes(Info{Comment: "mo-extended=3"}) != 3 {
		t.Error("the comment of an older file is not read")
	}
}
