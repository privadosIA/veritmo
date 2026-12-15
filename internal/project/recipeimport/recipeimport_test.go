package recipeimport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/pipeline"
	"veritmo/internal/project/recipe"
)

// golden reads what the pipeline writes in a file (its tests keep the goldens): the `parameters` layer and the recipe.
func golden(t *testing.T, name string) recipe.Blob {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "pipeline", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Parameters string          `json:"parameters"`
		Recipe     json.RawMessage `json:"recipe"`
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return recipe.Blob{Parameters: g.Parameters, Recipe: string(g.Recipe)}
}

// have installs every model; needs says which of them need a licence nobody accepted.
func have(needs map[string]string, accepted bool) Lookup {
	return func(file string) Info {
		return Info{Known: true, CatalogID: "cat-" + file, Name: file, Present: true, Licence: needs[file], Accepted: accepted}
	}
}

func TestAPictureCanBeMadeAgainWithTheSameSettingsAndSeed(t *testing.T) {
	b := golden(t, "recipe_picture.golden.json")
	p, err := FromBlob(b, have(nil, true))
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != SourceVeritmo || p.Kind != "picture" || p.Again == "" || p.Refused != "" || p.Dataset == "" {
		t.Fatalf("plan = %+v", p)
	}
	cfg, err := config.LoadBytes([]byte(p.Again))
	if err != nil {
		t.Fatalf("the project it writes does not load: %v\n%s", err, p.Again)
	}
	var want cache.ImageParams
	var r recipe.Recipe
	_ = json.Unmarshal([]byte(b.Recipe), &r)
	raw, _ := json.Marshal(r.Settings["image"])
	_ = json.Unmarshal(raw, &want)
	if cfg.Scenes[0].Seed == nil || int64(*cfg.Scenes[0].Seed) != want.Seed {
		t.Fatalf("seed = %v, want %d", cfg.Scenes[0].Seed, want.Seed)
	}
	// What the cache keys a picture by is the same, but for where the model files are named (the file carries base names, a project names them under models/).
	got := pipeline.SceneImageParams(cfg, cfg.Scenes[0], want.Seed, 0)
	for _, f := range []*string{&got.DiffusionModel, &got.LLM, &got.VAE, &want.DiffusionModel, &want.LLM, &want.VAE} {
		*f = filepath.Base(*f)
	}
	if got != want {
		t.Errorf("the settings differ:\n got  %+v\n want %+v", got, want)
	}
}

func TestAClipIsMadeAgainWithItsEngineAndLoRAsApart(t *testing.T) {
	p, err := FromBlob(golden(t, "recipe_clip.golden.json"), have(nil, true))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadBytes([]byte(p.Again))
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Again)
	}
	a := cfg.Defaults.Animate
	if a == nil || a.Engine != "minimax-h3" || !a.FirstFrame || a.Frames != 56 || a.FPS != 24 || len(a.LoRAs) != 2 || !a.LoRAs[0].Turbo || a.LoRAs[1].Trigger != "sty" {
		t.Fatalf("animate = %+v", a)
	}
	if !cfg.Scenes[0].Animate || cfg.Scenes[0].MotionPrompt != "they dance" || len(cfg.Scenes[0].LoRAs) != 0 {
		t.Errorf("scene = %+v", cfg.Scenes[0])
	}
	var names []string
	for _, m := range p.Models {
		names = append(names, m.File)
	}
	if !strings.Contains(strings.Join(names, " "), "h3turbo.safetensors") || !strings.Contains(strings.Join(names, " "), "krea2_turbo-Q4_K_M.gguf") {
		t.Errorf("models = %v", names)
	}
}

func TestAModelWhoseLicenceIsNotAcceptedRefusesTheItemAndOnlyIt(t *testing.T) {
	b := golden(t, "recipe_clip.golden.json")
	p, err := FromBlob(b, have(map[string]string{"h3.gguf": "minimax-h3-community"}, false))
	if err != nil {
		t.Fatal(err)
	}
	if p.Again != "" || !strings.Contains(p.Refused, "h3.gguf") || !strings.Contains(p.Refused, "minimax-h3-community") {
		t.Fatalf("an H3 clip without the acceptance was not refused: %+v", p)
	}
	if p.Dataset == "" {
		t.Error("the entry of the dataset needs no model: it should still be offered")
	}
	var state string
	for _, m := range p.Models {
		if m.File == "h3.gguf" {
			state = m.State
		}
	}
	if state != StateLicence {
		t.Errorf("state = %q", state)
	}
	// Accepted: made again.
	if p, _ := FromBlob(b, have(map[string]string{"h3.gguf": "minimax-h3-community"}, true)); p.Again == "" || p.Refused != "" {
		t.Errorf("accepted but refused: %+v", p)
	}
}

func TestTheModelsAreMarkedPresentMissingOrUnknown(t *testing.T) {
	look := func(file string) Info {
		switch file {
		case "h3.gguf":
			return Info{Known: true, CatalogID: "h3", Present: true}
		case "h3vae.safetensors":
			return Info{Known: true, CatalogID: "h3", Name: "MiniMax H3"}
		}
		return Info{}
	}
	p, err := FromBlob(golden(t, "recipe_clip.golden.json"), look)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Model{}
	for _, m := range p.Models {
		got[m.File] = m
	}
	if got["h3.gguf"].State != StatePresent || got["h3vae.safetensors"].State != StateMissing || got["h3vae.safetensors"].CatalogID != "h3" || got["h3llm.gguf"].State != StateUnknown {
		t.Errorf("models = %+v", got)
	}
}

func TestAFileWithNothingInItIsRefusedAndAGraphOfComfyUIIsTranslated(t *testing.T) {
	if _, err := FromBlob(recipe.Blob{}, nil); !errors.Is(err, ErrNoRecipe) {
		t.Errorf("err = %v", err)
	}
	graph, err := os.ReadFile(filepath.Join("..", "comfyimport", "testdata", "t2i_two_loras.json"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := FromBlob(recipe.Blob{Comfy: string(graph)}, have(nil, true))
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != SourceComfyUI || p.Kind != "picture" || p.Again == "" || len(p.Models) != 3 {
		t.Fatalf("plan = %+v", p)
	}
	cfg, err := config.LoadBytes([]byte(p.Again))
	if err != nil || len(cfg.Scenes[0].LoRAs) != 2 || cfg.Scenes[0].Prompt == "" {
		t.Fatalf("%v %+v\n%s", err, cfg, p.Again)
	}
	if _, err := FromBlob(recipe.Blob{Comfy: `{"1":{"class_type":`}, nil); err == nil {
		t.Error("a broken graph should be an error")
	}
	if _, err := FromBlob(recipe.Blob{Recipe: `{"v":0}`}, nil); err == nil {
		t.Error("a recipe with no version should be an error")
	}
	if n, err := FromBlob(recipe.Blob{Recipe: `{"v":99,"kind":"picture"}`}, nil); err != nil || len(n.Report) == 0 || !strings.Contains(n.Report[0], "newer Veritmo") {
		t.Errorf("a newer version is read with a note: %+v %v", n, err)
	}
}

func TestAFinalVideoOfAnotherKindIsNotMadeAgainYet(t *testing.T) {
	p, err := FromBlob(golden(t, "recipe_picture.golden.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	p.Recipe.Kind = "joined"
	raw, _ := json.Marshal(p.Recipe)
	q, err := FromBlob(recipe.Blob{Recipe: string(raw)}, nil)
	if err != nil || q.Again != "" || q.Refused == "" {
		t.Errorf("plan = %+v (%v)", q, err)
	}
}

// Opening a file reads it by its content: a PNG and an MP4 written with the recipe give the plan of the recipe.
func TestOpenReadsAPictureAndAVideoByTheirContent(t *testing.T) {
	b := golden(t, "recipe_clip.golden.json")
	var rec recipe.Recipe
	if err := json.Unmarshal([]byte(b.Recipe), &rec); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "no-extension")
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	if err := os.WriteFile(pngPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runner.NewExecRunner()
	if err := recipe.StampPNG(pngPath, recipe.LevelFull, &rec, b.Parameters, nil); err != nil {
		t.Fatal(err)
	}
	p, err := Open(context.Background(), r, pngPath, nil)
	if err != nil || p.Recipe == nil || p.Recipe.Kind != "clip" {
		t.Fatalf("png: %+v %v", p, err)
	}
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		mp4 := filepath.Join(dir, "clip.mp4")
		if out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=64x64:rate=10:duration=1", "-pix_fmt", "yuv420p", "-f", "mp4", mp4).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if _, err := Open(context.Background(), r, mp4, nil); !errors.Is(err, ErrNoRecipe) {
			t.Errorf("a video with no recipe: %v", err)
		}
		if err := recipe.StampVideo(context.Background(), r, mp4, recipe.LevelFull, &rec, b.Parameters, nil); err != nil {
			t.Fatal(err)
		}
		if p, err := Open(context.Background(), r, mp4, nil); err != nil || p.Recipe == nil || p.Again == "" {
			t.Fatalf("mp4: %+v %v", p, err)
		}
	}
	txt := filepath.Join(dir, "a.txt")
	_ = os.WriteFile(txt, []byte("hello, this is not a picture"), 0o644)
	if _, err := Open(context.Background(), r, txt, nil); err == nil {
		t.Error("a text file should not be opened")
	}
}

// A video made on a song the person brought lists the song as a source to bring: it is not in the file, nobody can download it, and the plan says so.
func TestAVideoOfAnOwnSongListsTheSongAsASourceToBring(t *testing.T) {
	raw, err := json.Marshal(recipe.Recipe{V: 1, Kind: "video", Engine: "veritmo", OwnSong: &recipe.OwnSong{Title: "Mi canción", SHA256: strings.Repeat("ab", 32), Seconds: 31.5}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := FromBlob(recipe.Blob{Recipe: string(raw)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Sources) != 1 || p.Sources[0] != (Source{Kind: SourceKindSong, Title: "Mi canción", SHA256: strings.Repeat("ab", 32), Seconds: 31.5, State: "bring"}) {
		t.Fatalf("sources = %+v", p.Sources)
	}
	if !p.Differs || !strings.Contains(strings.Join(p.Report, "\n"), "cannot be downloaded") {
		t.Errorf("differs %v, report %v", p.Differs, p.Report)
	}
	if len(p.Models) != 0 || len(p.Inputs) != 0 {
		t.Errorf("the song is neither a model nor a picture to give: %+v %+v", p.Models, p.Inputs)
	}
	// a video of a generated song has none
	raw, _ = json.Marshal(recipe.Recipe{V: 1, Kind: "video"})
	if p, err = FromBlob(recipe.Blob{Recipe: string(raw)}, nil); err != nil || len(p.Sources) != 0 {
		t.Errorf("a generated song: %v %+v", err, p.Sources)
	}
}

// A lyric video lists the video it was drawn over as a source to bring, as it lists a song.
func TestALyricVideoListsTheOwnVideoAsASourceToBring(t *testing.T) {
	raw, err := json.Marshal(recipe.Recipe{V: 1, Kind: "video", Engine: "veritmo", OwnSong: &recipe.OwnSong{Title: "Mi canción", SHA256: strings.Repeat("ab", 32), Seconds: 31.5},
		OwnVideo: &recipe.OwnVideo{Title: "Mi canción", SHA256: strings.Repeat("cd", 32), Seconds: 31.5}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := FromBlob(recipe.Blob{Recipe: string(raw)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []Source{
		{Kind: SourceKindSong, Title: "Mi canción", SHA256: strings.Repeat("ab", 32), Seconds: 31.5, State: "bring"},
		{Kind: SourceKindVideo, Title: "Mi canción", SHA256: strings.Repeat("cd", 32), Seconds: 31.5, State: "bring"},
	}
	if len(p.Sources) != 2 || p.Sources[0] != want[0] || p.Sources[1] != want[1] {
		t.Fatalf("sources = %+v", p.Sources)
	}
	if !p.Differs || !strings.Contains(strings.Join(p.Report, "\n"), "bring that video") {
		t.Errorf("differs %v, report %v", p.Differs, p.Report)
	}
	if len(p.Models) != 0 || len(p.Inputs) != 0 {
		t.Errorf("the video is neither a model nor a picture to give: %+v %+v", p.Models, p.Inputs)
	}
}
