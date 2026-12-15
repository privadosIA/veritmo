package pipeline

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/project/recipe"
)

func init() {
	// the exporter of these tests writes a tuple per scene, track and model
	DatasetExporter = func(cfg *config.Config) ([]byte, error) {
		var tuples [][]string
		for _, s := range cfg.Scenes {
			tuples = append(tuples, []string{s.ID, s.ID, "", s.Prompt})
		}
		for _, tr := range cfg.Tracks {
			tuples = append(tuples, []string{tr.ID, tr.ID, "", tr.Prompt})
		}
		for _, m := range cfg.Models {
			tuples = append(tuples, []string{m.ID, m.ID, "", m.Prompt})
		}
		return json.Marshal(tuples)
	}
}

func needTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("no " + tool)
		}
	}
}

func TestRecipe_ASongCarriesTheTrackThatMakesItAgain(t *testing.T) {
	needTools(t)
	stampRecipes = true
	defer func() { stampRecipes = false }()
	dir := t.TempDir()
	file := "out/song.mp3"
	if err := os.MkdirAll(filepath.Join(dir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=2", filepath.Join(dir, file)).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	cfg := &config.Config{Project: "album", Output: config.Output{Mode: config.ModeMusic}}
	cfg.Defaults.Music = &config.Music{ModelsDir: "/home/someone/models", Engine: "cli"}
	track := config.Track{ID: "t1", Prompt: "calm piano", Lyrics: "la la", BPM: ptr(90)}
	entry := export.MusicEntry{TrackID: "t1", EffectiveSeed: 77, Caption: "calm piano, enriched", LyricsSung: "la la", BPM: 90, SynthModel: "/home/someone/models/acestep.gguf", File: file,
		Params: map[string]any{"steps": 8}}
	r := runner.NewExecRunner()
	stampSong(context.Background(), r, events.New(&bytes.Buffer{}, true), cfg, track, entry, dir)
	b, err := recipe.ReadFile(context.Background(), r, filepath.Join(dir, file))
	if err != nil || b.Recipe == "" || b.Dataset == "" {
		t.Fatalf("the song carries %+v (%v)", b, err)
	}
	if strings.Contains(b.Recipe, "/home/someone") || strings.Contains(b.Recipe, dir) {
		t.Errorf("a path reached the recipe: %.300s", b.Recipe)
	}
	rec, err := recipe.Parse(b.Recipe)
	if err != nil || rec.Kind != "song" || rec.Project.Track != "t1" || rec.Engine != "ace-step" || rec.Model == nil || rec.Model.File != "acestep.gguf" {
		t.Fatalf("recipe = %+v (%v)", rec, err)
	}
	song := rec.Settings["song"].(map[string]any)
	tr := song["track"].(map[string]any)
	if tr["seed"].(float64) != 77 || tr["prompt"] != "calm piano" {
		t.Errorf("the track that makes it again = %+v", tr)
	}
	if m, _ := song["music"].(map[string]any); m["models_dir"] != nil {
		t.Errorf("where the machine keeps its weights is in the recipe: %+v", m)
	}
	// a song the person brought is theirs: never stamped
	own := config.Track{ID: "mine", OwnSong: "x.mp3", RightsConfirmed: true}
	before, _ := os.ReadFile(filepath.Join(dir, file))
	stampSong(context.Background(), r, events.New(&bytes.Buffer{}, true), cfg, own, entry, dir)
	if after, _ := os.ReadFile(filepath.Join(dir, file)); !bytes.Equal(before, after) {
		t.Error("the song of a track the person brought was rewritten")
	}
	// level none: the recipe is taken out
	cfg.Metadata = recipe.LevelNone
	stampSong(context.Background(), r, events.New(&bytes.Buffer{}, true), cfg, track, entry, dir)
	if b, _ := recipe.ReadFile(context.Background(), r, filepath.Join(dir, file)); b.Recipe != "" || b.Dataset != "" {
		t.Errorf("level none left %+v", b)
	}
}

func ptr[T any](v T) *T { return &v }

// assetGLB is the smallest binary glTF the recipe writer accepts: a JSON chunk with an asset and a BIN chunk.
func assetGLB() []byte {
	js := []byte(`{"asset":{"version":"2.0"}}`)
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	bin := []byte{1, 2, 3, 4}
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("glTF")
	w(uint32(2))
	w(uint32(12 + 8 + len(js) + 8 + len(bin)))
	w(uint32(len(js)))
	b.WriteString("JSON")
	b.Write(js)
	w(uint32(len(bin)))
	b.WriteString("BIN\x00")
	b.Write(bin)
	return b.Bytes()
}

func TestRecipe_A3DModelCarriesItsEntryAndAWebPageGraphicItsScene(t *testing.T) {
	stampRecipes = true
	defer func() { stampRecipes = false }()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gnome.glb"), assetGLB(), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Project: "gnomes", Output: config.Output{Mode: config.ModeModels3D}}
	e := config.ModelEntry{ID: "gnome", Prompt: "a garden gnome", Seed: ptr(5)}
	line := export.Models3DEntry{Entry: "gnome", Name: "gnome", File: "gnome.glb", Prompt: e.Prompt, Engine: "triposr", Detail: "normal", Seed: 6, Variant: 1, Triangles: 900}
	r := runner.NewExecRunner()
	stampModel(context.Background(), r, events.New(&bytes.Buffer{}, true), cfg, e, line, "abc123", dir)
	b, err := recipe.ReadFile(context.Background(), r, filepath.Join(dir, "gnome.glb"))
	if err != nil || b.Recipe == "" || b.Dataset == "" {
		t.Fatalf("the model carries %+v (%v)", b, err)
	}
	rec, _ := recipe.Parse(b.Recipe)
	entry := rec.Settings["model3d"].(map[string]any)["entry"].(map[string]any)
	if rec.Kind != "model3d" || entry["seed"].(float64) != 6 || entry["engine"] != "triposr" || len(rec.References) != 1 {
		t.Fatalf("recipe = %+v", rec)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "gnome.glb")); !bytes.Contains(got, []byte{1, 2, 3, 4}) {
		t.Error("the BIN chunk of the model was lost")
	}

	vid := &config.Config{Project: "v"}
	vid.Defaults.Resolution, vid.Defaults.FPS = "1280x720", 30
	g := graphicRecipe(vid, config.Scene{ID: "g1", MotionGraphic: "a bar chart that grows"})
	if g.Kind != "graphic" || g.Engine != "motion" || g.Settings["scene"].(map[string]any)["motion_graphic"] != "a bar chart that grows" {
		t.Fatalf("graphic = %+v", g)
	}
	if !isGraphicScene(config.Scene{MotionPart: "bars"}) || isGraphicScene(config.Scene{Prompt: "a cat"}) {
		t.Error("isGraphicScene is wrong")
	}
}
