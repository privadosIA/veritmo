package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/recipe"
)

// The real exporter is given by the server package (the pipeline cannot import it): these tests use one that writes a tuple per scene.
func init() {
	DatasetExporter = func(cfg *config.Config) ([]byte, error) {
		var tuples [][]string
		for _, s := range cfg.Scenes {
			tuples = append(tuples, []string{s.ID, s.ID, "", s.Prompt})
		}
		return json.Marshal(tuples)
	}
}

var updateRecipeGolden = flag.Bool("update-recipe", false, "rewrite the golden files of the recipe tests")

// recipeProject is a project with a scene that is drawn, a scene that is drawn and animated with H3 (two LoRAs) and an absolute path in its models, like a
// real install has: none of it may reach the files.
func recipeProject(t *testing.T) *config.Config {
	t.Helper()
	const y = `
project: demo
adult: false
output:
  mode: video
  file: out/demo.mp4
defaults:
  voice: voices/v.onnx
  resolution: 1024x576
  sampler: euler
  steps: 8
  fps: 24
  subject_prompt: two cats in colourful shirts
  negative_prompt: blurry
  model_set:
    diffusion_model: /home/someone/models/krea2_turbo-Q4_K_M.gguf
    llm: /home/someone/models/Qwen3VL-4B-Instruct-Q4_K_M.gguf
    vae: /home/someone/models/wan_2.1_vae.safetensors
    cfg_scale: 1
  animate:
    engine: minimax-h3
    first_frame: true
    diffusion_model: models/h3.gguf
    llm: models/h3llm.gguf
    vae: models/h3vae.safetensors
    audio_vae: models/h3avae.safetensors
    loras:
      - {file: models/h3turbo.safetensors, turbo: true}
      - {file: models/style.safetensors, weight: 0.7, trigger: sty}
scenes:
  - id: s01
    seed: 201
    silence_seconds: 2
    animate: true
    prompt: wide shot of the cats dancing
    motion_prompt: they dance
  - id: s02
    seed: 202
    silence_seconds: 2
    prompt: close-up of a cat
`
	cfg, err := config.LoadBytes([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func golden(t *testing.T, name string, v any) {
	t.Helper()
	got, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	p := filepath.Join("testdata", name)
	if *updateRecipeGolden {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (run with -update-recipe once)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs:\n%s\nwant:\n%s", name, got, want)
	}
}

func TestRecipeGolden_PictureClipAndVideo(t *testing.T) {
	cfg := recipeProject(t)
	dir := t.TempDir()
	pic, params := pictureRecipe(cfg, cfg.Scenes[0], dir)
	golden(t, "recipe_picture.golden.json", map[string]any{"recipe": pic, "parameters": params})
	clip, cparams := animationRecipe(cfg, cfg.Scenes[0], dir)
	golden(t, "recipe_clip.golden.json", map[string]any{"recipe": clip, "parameters": cparams})
	still, _ := recipeForScene(cfg, cfg.Scenes[1], dir)
	golden(t, "recipe_still_clip.golden.json", still)
}

func TestRecipe_APictureCarriesItsRecipeAndNoPath(t *testing.T) {
	stampRecipes = true
	defer func() { stampRecipes = false }()
	cfg := recipeProject(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "cache", "scene_s01.png")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	stampPicture(events.New(&log, true), cfg, cfg.Scenes[0], dir, filepath.Join("cache", "scene_s01.png"))
	blob, err := recipe.ReadPNG(p)
	if err != nil {
		t.Fatal(err)
	}
	if blob.Recipe == "" || blob.Dataset == "" || blob.Parameters == "" {
		t.Fatalf("layers missing: %+v (events: %s)", blob, log.String())
	}
	for _, s := range []string{blob.Recipe, blob.Dataset, blob.Parameters} {
		if strings.Contains(s, "/home/someone") || strings.Contains(s, dir) {
			t.Errorf("a path reached the file: %s", s)
		}
	}
	rec, err := recipe.Parse(blob.Recipe)
	if err != nil || rec.Kind != "picture" || rec.Project.Scene != "s01" || rec.Model == nil || rec.Model.File != "krea2_turbo-Q4_K_M.gguf" {
		t.Errorf("%v %+v", err, rec)
	}
	var tuples [][]string
	if err := json.Unmarshal([]byte(blob.Dataset), &tuples); err != nil || len(tuples) != 1 || tuples[0][0] != "s01" {
		t.Errorf("the dataset entry: %v %v", err, tuples)
	}
}

func TestRecipe_TheLevelOfTheProjectDecides(t *testing.T) {
	stampRecipes = true
	defer func() { stampRecipes = false }()
	for _, c := range []struct {
		level                   string
		params, dataset, recipe bool
	}{{"full", true, true, true}, {"dataset", true, true, false}, {"basic", true, false, false}, {"none", false, false, false}} {
		cfg := recipeProject(t)
		cfg.Metadata = c.level
		dir := t.TempDir()
		p := filepath.Join(dir, "x.png")
		var buf bytes.Buffer
		_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8)))
		// the drawing program wrote its own parameters text, as stable-diffusion.cpp does
		withSD, err := recipe.InsertPNG(buf.Bytes(), map[string]string{"parameters": "a cat\nSteps: 8, Seed: 1"})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, withSD, 0o644); err != nil {
			t.Fatal(err)
		}
		stampPicture(events.New(&bytes.Buffer{}, true), cfg, cfg.Scenes[0], dir, "x.png")
		b, _ := recipe.ReadPNG(p)
		if (b.Parameters != "") != c.params || (b.Dataset != "") != c.dataset || (b.Recipe != "") != c.recipe {
			t.Errorf("%s: parameters %v dataset %v recipe %v", c.level, b.Parameters != "", b.Dataset != "", b.Recipe != "")
		}
		if c.level != "none" && !strings.Contains(b.Parameters, "a cat") {
			t.Errorf("%s: the parameters of the drawing program were replaced: %q", c.level, b.Parameters)
		}
	}
}

func TestRecipe_AClipAndTheFinalVideoCarryTheirs(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("no ffprobe")
	}
	stampRecipes = true
	defer func() { stampRecipes = false }()
	cfg := recipeProject(t)
	dir := t.TempDir()
	make1 := func(name string) {
		if out, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=64x64:d=1", "-pix_fmt", "yuv420p", filepath.Join(dir, name)).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	make1("anim.mp4")
	make1("final.mp4")
	r := runner.NewExecRunner()
	em := events.New(&bytes.Buffer{}, true)
	stampClip(context.Background(), r, em, cfg, cfg.Scenes[0], dir, "anim.mp4")
	b, err := recipe.ReadVideo(context.Background(), r, filepath.Join(dir, "anim.mp4"))
	if err != nil || b.Recipe == "" || b.Dataset == "" {
		t.Fatalf("the clip: %v %+v", err, b)
	}
	rec, _ := recipe.Parse(b.Recipe)
	if rec.Kind != "clip" || rec.Engine != "minimax-h3" || len(rec.LoRAs) != 2 || rec.Settings["animate"] == nil {
		t.Errorf("the clip's recipe: %+v", rec)
	}
	stampFinalVideo(context.Background(), r, em, cfg, dir, "final.mp4")
	b, err = recipe.ReadVideo(context.Background(), r, filepath.Join(dir, "final.mp4"))
	if err != nil || b.Recipe == "" {
		t.Fatalf("the video: %v %+v", err, b)
	}
	rec, _ = recipe.Parse(b.Recipe)
	if rec.Kind != "video" || len(rec.Parts) != 2 {
		t.Errorf("the video's recipe: kind %s parts %d", rec.Kind, len(rec.Parts))
	}
	var tuples [][]string
	if err := json.Unmarshal([]byte(b.Dataset), &tuples); err != nil || len(tuples) != 2 {
		t.Errorf("the video's dataset: %v %v", err, tuples)
	}
	for _, s := range []string{b.Recipe, b.Dataset} {
		if strings.Contains(s, "/home/someone") || strings.Contains(s, dir) {
			t.Errorf("a path reached the video: %.200s", s)
		}
	}
}

// A server keeps its projects under a relative folder ("projects/<id>") and its runner works inside it: the recipe of a clip must still reach the file. The
// path was joined to the folder and then looked for inside it again, so the clip of a videoclip run said "could not be given its recipe" in production, where
// the tests (absolute temporary folders, a runner that does not change folder) never saw it.
func TestRecipe_AClipIsStampedWhenTheProjectFolderIsRelativeAndTheRunnerWorksInIt(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("no ffprobe")
	}
	stampRecipes = true
	defer func() { stampRecipes = false }()
	cfg := recipeProject(t)
	parent := t.TempDir()
	t.Chdir(parent)
	base := filepath.Join("projects", "demo")
	if err := os.MkdirAll(filepath.Join(base, "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	clip := filepath.Join("cache", "scene_01_shot.mp4")
	if out, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=64x64:d=1", "-pix_fmt", "yuv420p", filepath.Join(base, clip)).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	r := dirRunner{r: runner.NewExecRunner(), dir: base} // what Run gives every command of the pipeline
	var log bytes.Buffer
	em := events.New(&log, true)
	stampClip(context.Background(), r, em, cfg, cfg.Scenes[0], base, clip)
	if strings.Contains(log.String(), "could not be given its recipe") {
		t.Fatalf("the clip could not be stamped: %s", log.String())
	}
	b, err := recipe.ReadVideo(context.Background(), runner.NewExecRunner(), filepath.Join(base, clip))
	if err != nil || b.Recipe == "" {
		t.Fatalf("the clip carries no recipe: %v %+v", err, b)
	}
}

// A run in images mode (what the generation and retouch API make) leaves in out/ pictures that carry their recipe, one per variant with its own seed.
func TestRecipe_TheImagesOfAnImagesRunCarryTheirs(t *testing.T) {
	chdirTemp(t)
	stampRecipes = true
	t.Cleanup(func() { stampRecipes = false })
	cfg := imagesConfig(t)
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		for i, a := range inv.Args {
			if a == "-o" && i+1 < len(inv.Args) {
				p := inv.Args[i+1]
				_ = os.MkdirAll(filepath.Dir(p), 0o755)
				var buf bytes.Buffer
				_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8)))
				_ = os.WriteFile(p, buf.Bytes(), 0o644)
			}
		}
		return runner.ScriptedResult{}
	})
	var out bytes.Buffer
	emitter := events.New(&out, true)
	manifest := &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	runImages(context.Background(), cfg, emitter, fr, manifest, cache.NewOnlyFilter(""), false, nil, RandomSeed, "", nil, nil)
	for _, name := range []string{"intro.png", "hero_v1.png", "hero_v3.png"} {
		blob, err := recipe.ReadPNG(filepath.Join("out", "proj", name))
		if err != nil || blob.Recipe == "" || blob.Parameters == "" {
			t.Fatalf("%s carries no recipe: %v %+v", name, err, blob)
		}
		if strings.Contains(blob.Recipe, "/tmp") || strings.Contains(blob.Recipe, os.Getenv("HOME")) {
			t.Errorf("%s: the recipe names a path: %s", name, blob.Recipe)
		}
	}
	a, _ := recipe.ReadPNG(filepath.Join("out", "proj", "hero_v1.png"))
	b, _ := recipe.ReadPNG(filepath.Join("out", "proj", "hero_v3.png"))
	if a.Recipe == b.Recipe {
		t.Error("two variants carry the same recipe: the seed should differ")
	}
}

// The video of a song the person brought names the song in its recipe (title, hash, length) and never carries its audio; a project whose song was generated
// names nothing.
func TestRecipe_TheVideoOfAnOwnSongNamesItAndNeverCarriesIt(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("no " + tool)
		}
	}
	stampRecipes = true
	defer func() { stampRecipes = false }()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, config.SourcesSubdir), 0o755); err != nil {
		t.Fatal(err)
	}
	song := filepath.Join(dir, config.SourcesSubdir, "song.mp3")
	if out, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=3", song).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if out, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=64x64:d=1", "-pix_fmt", "yuv420p", filepath.Join(dir, "final.mp4")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	sum, _ := cache.FileSHA256(song)
	r := runner.NewExecRunner()
	em := events.New(&bytes.Buffer{}, true)
	read := func(cfg *config.Config) *recipe.Recipe {
		t.Helper()
		stampFinalVideo(context.Background(), r, em, cfg, dir, "final.mp4")
		b, err := recipe.ReadVideo(context.Background(), r, filepath.Join(dir, "final.mp4"))
		if err != nil || b.Recipe == "" {
			t.Fatalf("the video: %v %+v", err, b)
		}
		rec, err := recipe.Parse(b.Recipe)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(b.Recipe, dir) {
			t.Errorf("a path reached the recipe: %.200s", b.Recipe)
		}
		return rec
	}

	cfg := recipeProject(t)
	cfg.BGM = &config.BGM{File: "song.mp3", SongMaster: true}
	cfg.OwnSong = "Mi canción"
	rec := read(cfg)
	if rec.OwnSong == nil || rec.OwnSong.Title != "Mi canción" || rec.OwnSong.SHA256 != sum || rec.OwnSong.Seconds < 2.9 || rec.OwnSong.Seconds > 3.1 {
		t.Fatalf("own_song = %+v", rec.OwnSong)
	}
	// the song of the scenes of a motion project (defaults.motion.song) is found the same way
	cfg = recipeProject(t)
	cfg.OwnSong = "Mi canción"
	cfg.Defaults.Motion = &config.MotionDefaults{Song: "song.mp3"}
	if rec = read(cfg); rec.OwnSong == nil || rec.OwnSong.SHA256 != sum {
		t.Errorf("own_song of a motion project = %+v", rec.OwnSong)
	}
	// a generated song names nothing
	cfg = recipeProject(t)
	cfg.BGM = &config.BGM{File: "song.mp3", SongMaster: true}
	if rec = read(cfg); rec.OwnSong != nil {
		t.Errorf("a generated song is named: %+v", rec.OwnSong)
	}
	// a project that names it but whose file is gone writes none rather than a wrong hash
	cfg = recipeProject(t)
	cfg.BGM = &config.BGM{File: "gone.mp3"}
	cfg.OwnSong = "Mi canción"
	if rec = read(cfg); rec.OwnSong != nil {
		t.Errorf("own_song of a missing file: %+v", rec.OwnSong)
	}
}

// The video drawn over the person's own video names it in its recipe (title, hash, length) and never carries it.
func TestRecipe_TheVideoOverAnOwnVideoNamesItAndNeverCarriesIt(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("no " + tool)
		}
	}
	stampRecipes = true
	defer func() { stampRecipes = false }()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, config.SourcesSubdir), 0o755); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(dir, config.SourcesSubdir, "mi-video.mp4")
	if out, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "testsrc=d=3:s=64x64:r=25", "-f", "lavfi", "-i", "sine=d=3", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-shortest", own).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if out, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=64x64:d=1", "-pix_fmt", "yuv420p", filepath.Join(dir, "final.mp4")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	sum, _ := cache.FileSHA256(own)
	r := runner.NewExecRunner()
	read := func(cfg *config.Config) *recipe.Recipe {
		t.Helper()
		stampFinalVideo(context.Background(), r, events.New(&bytes.Buffer{}, true), cfg, dir, "final.mp4")
		b, err := recipe.ReadVideo(context.Background(), r, filepath.Join(dir, "final.mp4"))
		if err != nil || b.Recipe == "" {
			t.Fatalf("the video: %v %+v", err, b)
		}
		rec, err := recipe.Parse(b.Recipe)
		if err != nil {
			t.Fatal(err)
		}
		return rec
	}
	cfg := recipeProject(t)
	cfg.OwnSong, cfg.OwnVideo = "Mi canción", "mi-video.mp4"
	rec := read(cfg)
	if rec.OwnVideo == nil || rec.OwnVideo.Title != "Mi canción" || rec.OwnVideo.SHA256 != sum || rec.OwnVideo.Seconds < 2.9 || rec.OwnVideo.Seconds > 3.1 {
		t.Fatalf("own_video = %+v", rec.OwnVideo)
	}
	cfg = recipeProject(t)
	if rec = read(cfg); rec.OwnVideo != nil {
		t.Errorf("a video over no own video names one: %+v", rec.OwnVideo)
	}
	cfg = recipeProject(t)
	cfg.OwnVideo = "gone.mp4"
	if rec = read(cfg); rec.OwnVideo != nil {
		t.Errorf("own_video of a missing file: %+v", rec.OwnVideo)
	}
}
