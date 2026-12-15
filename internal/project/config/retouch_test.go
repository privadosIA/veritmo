package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func retouchCfg(dir string) *Config {
	return &Config{
		Defaults: Defaults{Retouch: &Retouch{ModelSet: ModelSet{DiffusionModel: "k.gguf", VAE: "ae.safetensors", ClipL: "c.safetensors", T5XXL: "t.safetensors"}}},
		Scenes:   []Scene{{ID: "a", Prompt: "put him on a roof", Retouch: "evan.png"}},
	}
}

func TestRetouchViewSwapsTheModelAndTheInput(t *testing.T) {
	c := retouchCfg("")
	c.Defaults.Model, c.Defaults.Steps = "draw.safetensors", 8
	view, s := c.RetouchView(c.Scenes[0])
	if s.InitImage != "evan.png" || s.Retouch != "" || s.Strength != nil {
		t.Errorf("the reference must be the picture to edit: %+v", s)
	}
	if view.Defaults.Model != "" || view.Defaults.ModelSet == nil || !view.Defaults.ModelSet.Edit || view.Defaults.ModelSet.DiffusionModel != "k.gguf" {
		t.Errorf("the editing model must replace the drawing one: %+v", view.Defaults)
	}
	if view.Defaults.Steps != DefaultRetouchSteps {
		t.Errorf("steps = %d, want %d", view.Defaults.Steps, DefaultRetouchSteps)
	}
	if c.Defaults.Model != "draw.safetensors" || c.Defaults.Steps != 8 || c.Defaults.ModelSet != nil {
		t.Errorf("the project's own settings must not change: %+v", c.Defaults)
	}
	plain, same := c.RetouchView(Scene{ID: "b", Prompt: "x"})
	if plain != c || same.ID != "b" {
		t.Error("a scene without retouch comes back as it is")
	}
}

func TestRetouchIsChecked(t *testing.T) {
	dir := t.TempDir()
	stat := func(p string) string { return filepath.Join(dir, p) }
	os.MkdirAll(filepath.Join(dir, SourcesSubdir), 0o755)
	os.WriteFile(filepath.Join(dir, SourcesSubdir, "evan.png"), []byte("x"), 0o644)
	if errs := retouchCfg(dir).validateSceneRetouch(retouchCfg(dir).Scenes[0], stat); len(errs) != 0 {
		t.Fatalf("a valid retouch was refused: %v", errs)
	}
	cases := map[string]func(c *Config){
		"needs defaults.retouch":      func(c *Config) { c.Defaults.Retouch = nil },
		"not found in":                func(c *Config) { c.Scenes[0].Retouch = "other.png" },
		"not a path":                  func(c *Config) { c.Scenes[0].Retouch = "../evan.png" },
		"cannot have image":           func(c *Config) { c.Scenes[0].Image = "evan.png" },
		"cannot have image, clip, ":   func(c *Config) { c.Scenes[0].InitImage = "evan.png" },
		"cannot have image, clip, d ": func(c *Config) { c.Scenes[0].DependsOn = "z" },
	}
	for want, mod := range cases {
		c := retouchCfg(dir)
		mod(c)
		var got []string
		for _, e := range c.validateSceneRetouch(c.Scenes[0], stat) {
			got = append(got, e.Error())
		}
		if !strings.Contains(strings.Join(got, "|"), strings.TrimSpace(strings.Split(want, ",")[0])) {
			t.Errorf("%q: errors = %v", want, got)
		}
	}
	bad := retouchCfg(dir)
	bad.Defaults.Retouch.ModelSet.T5XXL = ""
	if errs := bad.validateRetouchDefaults(stat); len(errs) == 0 {
		t.Error("an editing set without its text encoder must be refused")
	}
}

// defaults.retouch.resolution is the size the editing model draws at; the project's own size is left alone, and a wrong one is refused.
func TestRetouchResolutionIsTheSizeOfTheEditingModelOnly(t *testing.T) {
	c := retouchCfg("")
	c.Defaults.Resolution = "768x416"
	if view, _ := c.RetouchView(c.Scenes[0]); view.Defaults.Resolution != "768x416" {
		t.Errorf("without a resolution of its own the editing model draws at the project's: %q", view.Defaults.Resolution)
	}
	c.Defaults.Retouch.Resolution = "1024x560"
	view, _ := c.RetouchView(c.Scenes[0])
	if view.Defaults.Resolution != "1024x560" || c.Defaults.Resolution != "768x416" {
		t.Errorf("the editing model draws larger and the project's size does not change: %q, %q", view.Defaults.Resolution, c.Defaults.Resolution)
	}
	dir := t.TempDir()
	stat := func(p string) string { return filepath.Join(dir, p) }
	os.MkdirAll(filepath.Join(dir, "models"), 0o755)
	for _, f := range []string{"k.gguf", "ae.safetensors", "c.safetensors", "t.safetensors"} {
		os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644)
	}
	if errs := c.validateRetouchDefaults(stat); len(errs) != 0 {
		t.Fatalf("a valid resolution was refused: %v", errs)
	}
	for _, bad := range []string{"1000x560", "big", "0x0"} {
		c.Defaults.Retouch.Resolution = bad
		errs := c.validateRetouchDefaults(stat)
		found := false
		for _, e := range errs {
			found = found || strings.Contains(e.Error(), "defaults.retouch.resolution")
		}
		if !found {
			t.Errorf("%q must be refused: %v", bad, errs)
		}
	}
}

// A refresh is the editing model drawing lightly from the frame of a chained clip, with the cast's reference as the identity.
func TestRefreshViewDrawsFromTheFrameWithTheReference(t *testing.T) {
	c := retouchCfg("")
	c.Scenes = append(c.Scenes, Scene{ID: "b", Prompt: "he runs", DependsOn: "a", Refresh: "evan.png", Animate: true})
	view, s := c.RefreshView(c.Scenes[1], "cache/scene_b.refresh.png")
	if s.InitImage != "evan.png" || s.Frame != "cache/scene_b.refresh.png" || s.Refresh != "" || s.DependsOn != "" || s.Retouch != "" {
		t.Errorf("the reference is the picture to fit, the frame what is drawn from: %+v", s)
	}
	if s.Strength == nil || *s.Strength != DefaultRefreshStrength || s.ResolvedStrength() != 0.3 {
		t.Errorf("the default strength of a refresh is %v: %+v", DefaultRefreshStrength, s.Strength)
	}
	if view.Defaults.ModelSet == nil || !view.Defaults.ModelSet.Edit || view.Defaults.ModelSet.DiffusionModel != "k.gguf" {
		t.Errorf("the editing model draws it: %+v", view.Defaults.ModelSet)
	}
	v := 0.4
	c.Defaults.Retouch.RefreshStrength = &v
	if _, s := c.RefreshView(c.Scenes[1], "f.png"); *s.Strength != 0.4 || c.RefreshStrength() != 0.4 {
		t.Errorf("refresh_strength must be used: %v", *s.Strength)
	}
	if same, plain := c.RefreshView(Scene{ID: "c", Prompt: "x"}, "f.png"); same != c || plain.Frame != "" {
		t.Error("a scene without refresh comes back as it is")
	}
}

func TestRefreshIsChecked(t *testing.T) {
	dir := t.TempDir()
	stat := func(p string) string { return filepath.Join(dir, p) }
	os.MkdirAll(filepath.Join(dir, SourcesSubdir), 0o755)
	os.WriteFile(filepath.Join(dir, SourcesSubdir, "evan.png"), []byte("x"), 0o644)
	good := func() *Config {
		c := retouchCfg(dir)
		c.Scenes = append(c.Scenes, Scene{ID: "b", Prompt: "he runs", DependsOn: "a", Refresh: "evan.png", Animate: true})
		return c
	}
	if errs := good().validateSceneRefresh(good().Scenes[1], stat); len(errs) != 0 {
		t.Fatalf("a valid refresh was refused: %v", errs)
	}
	cases := map[string]func(c *Config){
		"it needs depends_on":    func(c *Config) { c.Scenes[1].DependsOn = "" },
		"needs defaults.retouch": func(c *Config) { c.Defaults.Retouch = nil },
		"not found in":           func(c *Config) { c.Scenes[1].Refresh = "other.png" },
		"not a path":             func(c *Config) { c.Scenes[1].Refresh = "../evan.png" },
	}
	for want, mod := range cases {
		c := good()
		mod(c)
		var all []string
		for _, e := range c.validateSceneRefresh(c.Scenes[1], stat) {
			all = append(all, e.Error())
		}
		if !strings.Contains(strings.Join(all, "\n"), want) {
			t.Errorf("%s: not refused: %v", want, all)
		}
	}
	for _, bad := range []float64{0, 1, -0.1, 1.5} {
		c := good()
		c.Defaults.Retouch.RefreshStrength = &bad
		var all []string
		for _, e := range c.validateRetouchDefaults(stat) {
			all = append(all, e.Error())
		}
		if !strings.Contains(strings.Join(all, "\n"), "refresh_strength") {
			t.Errorf("refresh_strength %v must be refused: %v", bad, all)
		}
	}
}

func ideogramRetouchCfg() *Config {
	c := retouchCfg("")
	c.Defaults.Retouch.ModelSet = ModelSet{Ideogram: true, DiffusionModel: "i.gguf", LLM: "q.gguf", VAE: "ae.safetensors"}
	return c
}

func TestIdeogramRetouchIsItsOwnFamily(t *testing.T) {
	dir := t.TempDir()
	stat := func(p string) string { return filepath.Join(dir, p) }
	for _, f := range []string{"i.gguf", "q.gguf", "ae.safetensors"} {
		os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644)
	}
	c := ideogramRetouchCfg()
	if errs := c.validateRetouchDefaults(stat); len(errs) != 0 {
		t.Fatalf("an Ideogram set (diffusion model, llm, vae) is whole: %v", errs)
	}
	if ms := c.Defaults.Retouch.ModelSet; ms.QwenEdit() {
		t.Error("an Ideogram set is not a Qwen-Image-Edit one, though it has an llm")
	}
	for _, mod := range []func(*ModelSet){func(m *ModelSet) { m.ClipL = "c" }, func(m *ModelSet) { m.T5XXL = "t" }, func(m *ModelSet) { m.LLMVision = "v" }} {
		bad := ideogramRetouchCfg()
		mod(&bad.Defaults.Retouch.ModelSet)
		if errs := bad.validateRetouchDefaults(stat); len(errs) == 0 {
			t.Error("the encoders of the other families do not go with Ideogram")
		}
	}
	view, _ := c.RetouchView(c.Scenes[0])
	if !view.Defaults.ModelSet.Ideogram || !view.Defaults.ModelSet.Edit {
		t.Errorf("the retouch view keeps the family: %+v", view.Defaults.ModelSet)
	}
}

func TestRetouchRefsNeedIdeogramAndAreChecked(t *testing.T) {
	dir := t.TempDir()
	stat := func(p string) string { return filepath.Join(dir, p) }
	os.MkdirAll(filepath.Join(dir, SourcesSubdir), 0o755)
	for _, f := range []string{"evan.png", "ana.png", "luis.png", "eva.png", "pau.png"} {
		os.WriteFile(filepath.Join(dir, SourcesSubdir, f), []byte("x"), 0o644)
	}
	good := ideogramRetouchCfg()
	good.Scenes[0].RetouchRefs = []string{"ana.png", "luis.png", "eva.png"}
	if errs := good.validateSceneRetouch(good.Scenes[0], stat); len(errs) != 0 {
		t.Fatalf("up to %d extra pictures are fine: %v", MaxRetouchRefs, errs)
	}
	cases := map[string]func(c *Config){
		"need the Ideogram editing model": func(c *Config) { c.Defaults.Retouch = retouchCfg("").Defaults.Retouch },
		"at most 3":                       func(c *Config) { c.Scenes[0].RetouchRefs = append(c.Scenes[0].RetouchRefs, "pau.png") },
		"already one of":                  func(c *Config) { c.Scenes[0].RetouchRefs = []string{"evan.png"} },
		"already one of ":                 func(c *Config) { c.Scenes[0].RetouchRefs = []string{"ana.png", "ana.png"} },
		"not found in":                    func(c *Config) { c.Scenes[0].RetouchRefs = []string{"nobody.png"} },
		"not a path":                      func(c *Config) { c.Scenes[0].RetouchRefs = []string{"../ana.png"} },
		"it has none":                     func(c *Config) { c.Scenes[0].Retouch = "" },
	}
	for want, mod := range cases {
		c := ideogramRetouchCfg()
		c.Scenes[0].RetouchRefs = []string{"ana.png", "luis.png", "eva.png"}
		mod(c)
		var got []string
		for _, e := range c.validateSceneRetouch(c.Scenes[0], stat) {
			got = append(got, e.Error())
		}
		if !strings.Contains(strings.Join(got, "|"), strings.TrimSpace(want)) {
			t.Errorf("%q: errors = %v", want, got)
		}
	}
}

func TestRefreshIsNotOfferedWithTheIdeogramEditingModel(t *testing.T) {
	dir := t.TempDir()
	stat := func(p string) string { return filepath.Join(dir, p) }
	os.MkdirAll(filepath.Join(dir, SourcesSubdir), 0o755)
	os.WriteFile(filepath.Join(dir, SourcesSubdir, "evan.png"), []byte("x"), 0o644)
	c := ideogramRetouchCfg()
	s := Scene{ID: "b", Prompt: "x", Refresh: "evan.png", DependsOn: "a"}
	var got []string
	for _, e := range c.validateSceneRefresh(s, stat) {
		got = append(got, e.Error())
	}
	if !strings.Contains(strings.Join(got, "|"), "worse with the Ideogram") {
		t.Errorf("errors = %v", got)
	}
}
