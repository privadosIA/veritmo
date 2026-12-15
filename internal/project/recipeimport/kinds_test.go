package recipeimport

import (
	"encoding/json"
	"strings"
	"testing"

	"veritmo/internal/project/config"
	"veritmo/internal/project/recipe"
)

func planOf(t *testing.T, r recipe.Recipe) *Plan {
	t.Helper()
	r.V = recipe.Version
	raw, _ := json.Marshal(r)
	p, err := FromBlob(recipe.Blob{Recipe: string(raw)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestASongIsMadeAgainFromItsTrackWithTheSeedItWasMadeWith(t *testing.T) {
	p := planOf(t, recipe.Recipe{Kind: "song", Mode: "music", Engine: "ace-step", Project: &recipe.Project{Name: "album", Track: "t1"},
		Settings: map[string]any{"song": map[string]any{
			"track": map[string]any{"id": "t1", "prompt": "calm piano", "lyrics": "la la", "seed": 77, "bpm": 90},
			"music": map[string]any{"output_format": "mp3", "inference_steps": 8},
		}}})
	if p.Refused != "" || p.Again == "" {
		t.Fatalf("plan = %+v", p)
	}
	cfg, err := config.LoadBytes([]byte(p.Again))
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Again)
	}
	if cfg.Output.Mode != config.ModeMusic || len(cfg.Tracks) != 1 || cfg.Tracks[0].Prompt != "calm piano" || *cfg.Tracks[0].Seed != 77 || cfg.Defaults.Music.InferenceSteps != 8 {
		t.Fatalf("project = %+v", cfg)
	}
	// a song made from another one says what it needs
	q := planOf(t, recipe.Recipe{Kind: "song", Settings: map[string]any{"song": map[string]any{"track": map[string]any{"id": "t2", "prompt": "x", "task": "cover", "source": "base.mp3"}}}})
	if !strings.Contains(strings.Join(q.Report, " "), "base.mp3") {
		t.Errorf("report = %v", q.Report)
	}
}

func TestA3DModelIsMadeAgainFromItsEntry(t *testing.T) {
	p := planOf(t, recipe.Recipe{Kind: "model3d", Mode: "models3d", Engine: "triposr", Project: &recipe.Project{Name: "gnomes", Model: "gnome"},
		Settings: map[string]any{"model3d": map[string]any{"entry": map[string]any{"id": "gnome", "prompt": "a garden gnome", "engine": "triposr", "detail": "normal", "seed": 6}}}})
	if p.Refused != "" {
		t.Fatalf("refused: %s", p.Refused)
	}
	cfg, err := config.LoadBytes([]byte(p.Again))
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Again)
	}
	if len(cfg.Models) != 1 || cfg.Models[0].Prompt != "a garden gnome" || *cfg.Models[0].Seed != 6 {
		t.Fatalf("models = %+v", cfg.Models)
	}
}

func TestAGraphicIsMadeAgainFromItsSceneAndSaysItWillDiffer(t *testing.T) {
	p := planOf(t, recipe.Recipe{Kind: "graphic", Engine: "motion", Project: &recipe.Project{Name: "v", Scene: "g1"},
		Settings: map[string]any{"scene": map[string]any{"id": "g1", "motion_graphic": "a bar chart that grows", "silence_seconds": 3}, "output": map[string]any{"resolution": "1280x720", "fps": 30}}})
	if p.Refused != "" || !strings.Contains(strings.Join(p.Report, " "), "not the same drawing") {
		t.Fatalf("plan = %+v", p)
	}
	cfg, err := config.LoadBytes([]byte(p.Again))
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Again)
	}
	if len(cfg.Scenes) != 1 || cfg.Scenes[0].MotionGraphic != "a bar chart that grows" {
		t.Fatalf("scenes = %+v", cfg.Scenes)
	}
}

func TestAFinalVideoIsMadeAgainFromTheRecipesOfItsParts(t *testing.T) {
	pic := func(id, prompt string) json.RawMessage {
		raw, _ := json.Marshal(recipe.Recipe{V: 1, Kind: "picture", Project: &recipe.Project{Scene: id}, Settings: map[string]any{"image": map[string]any{"prompt": prompt, "seed": 3, "resolution": "512x512", "steps": 8}}})
		return raw
	}
	gr, _ := json.Marshal(recipe.Recipe{V: 1, Kind: "graphic", Project: &recipe.Project{Scene: "g"}, Settings: map[string]any{"scene": map[string]any{"id": "g", "motion_graphic": "title card"}}})
	p := planOf(t, recipe.Recipe{Kind: "video", Mode: "video", Parts: []json.RawMessage{pic("s01", "a cat"), gr, pic("s01", "a dog"), json.RawMessage(`{"v":1,"kind":"clip"}`)}})
	if p.Refused != "" {
		t.Fatalf("refused: %s", p.Refused)
	}
	cfg, err := config.LoadBytes([]byte(p.Again))
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Again)
	}
	if len(cfg.Scenes) != 3 || cfg.Scenes[0].ID == cfg.Scenes[2].ID {
		t.Fatalf("scenes = %+v", cfg.Scenes)
	}
	if !strings.Contains(strings.Join(p.Report, " "), "not made again") {
		t.Errorf("report = %v", p.Report)
	}
}

func TestAPieceOfAChoppedSongIsNotMadeAgainAloneAndNamesTheSong(t *testing.T) {
	p := planOf(t, recipe.Recipe{Kind: "piece", References: []recipe.Reference{{Role: "song", SHA256: "0123456789abcdef0123", Kind: "audio"}}})
	if p.Again != "" || !strings.Contains(p.Refused, "0123456789ab") {
		t.Fatalf("plan = %+v", p)
	}
}
