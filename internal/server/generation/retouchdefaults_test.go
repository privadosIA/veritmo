package generation

import (
	"errors"
	"strings"
	"testing"

	"veritmo/internal/platform/settings"
	"veritmo/internal/server/servertest"
)

// A project that redraws references takes the editing model that is installed and fits this machine: the same one the image-edit API defaults to.
func TestRetouchDefaultsAreTheBestInstalledEditingModel(t *testing.T) {
	s := genServer(t, fullCatalog())
	r, err := s.RetouchDefaults()
	if err != nil {
		t.Fatal(err)
	}
	ms := r.ModelSet
	if !ms.Edit || ms.DiffusionModel == "" || !strings.HasPrefix(ms.DiffusionModel, "models/") || ms.VAE == "" {
		t.Fatalf("not an editing set with its files: %+v", ms)
	}
	if ms.QwenEdit() == (ms.ClipL != "") || (!ms.QwenEdit() && ms.T5XXL == "") || (ms.QwenEdit() && ms.LLMVision == "") {
		t.Errorf("one family of text encoders, whole: %+v", ms)
	}
	// a machine too small for any editing model, or one that has none installed, is told what to add
	s.GenMachine = func() planMachine { return machine(2048, 4) }
	if _, err := s.RetouchDefaults(); err == nil || !strings.Contains(err.Error(), "no editing model") {
		t.Errorf("err = %v", err)
	}
}

func isolateLicences(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
}

// Ideogram is listed first, but it is never the one chosen for the person while its licence is not accepted (then the default is Kontext), even when it is
// the only one installed; once accepted it is the default.
func TestIdeogramIsNeverChosenBeforeItsLicenceIsAccepted(t *testing.T) {
	isolateLicences(t)
	ms := buildImageModels([]catalogEntry{tQwen(), tKontext(), tIdeogram()}, machine(16384, 32))
	if ms[0].ID != "ideogram" || ms[1].ID != "kontext" || ms[2].ID != "qwen" || ms[0].Default || !ms[1].Default {
		t.Fatalf("order and default before the licence: %+v", ms)
	}
	if err := settings.AcceptLicence("ideogram-non-commercial", "t"); err != nil {
		t.Fatal(err)
	}
	ms = buildImageModels([]catalogEntry{tQwen(), tKontext(), tIdeogram()}, machine(16384, 32))
	if !ms[0].Default || ms[1].Default {
		t.Fatalf("accepted: Ideogram is the default: %+v", ms)
	}
	if ms[0].Family != "ideogram4" || ms[1].Family != "" {
		t.Errorf("the family travels with the model: %+v", ms)
	}
	h := &Handler{}
	if r, err := h.retouchOf([]catalogEntry{tKontext(), tIdeogram()}, machine(16384, 32)); err != nil || !r.ModelSet.Ideogram {
		t.Errorf("the default retouch is Ideogram: %+v %v", r, err)
	}
	if r, err := h.retouchOfFamily([]catalogEntry{tKontext(), tIdeogram()}, machine(16384, 32), true); err != nil || r.ModelSet.Ideogram {
		t.Errorf("without Ideogram it is Kontext: %+v %v", r, err)
	}
	noBin := machine(16384, 32)
	noBin.NoIdeogram = true
	if r, err := h.retouchOf([]catalogEntry{tKontext(), tIdeogram()}, noBin); err != nil || r.ModelSet.Ideogram {
		t.Errorf("without sd-ideogram the default is Kontext: %+v %v", r, err)
	}
	if _, err := h.ideogramRetouch([]catalogEntry{tIdeogram()}, noBin); err == nil || !strings.Contains(err.Error(), "sd-ideogram") {
		t.Errorf("asked by name without the program: %v", err)
	}
	if v := buildImageModels([]catalogEntry{tIdeogram()}, noBin)[0]; v.Available || !strings.Contains(v.Reason, "SD_VARIANT=ideogram") {
		t.Errorf("listed with the reason: %+v", v)
	}
	isolateLicences(t)
	only := buildImageModels([]catalogEntry{tIdeogram()}, machine(16384, 32))
	if only[0].Available || only[0].Default || !strings.Contains(only[0].Reason, "ideogram-non-commercial") {
		t.Errorf("alone and unaccepted it is listed as unavailable, saying which licence to accept: %+v", only[0])
	}
	if _, err := (&Handler{}).retouchOf([]catalogEntry{tIdeogram()}, machine(16384, 32)); err == nil {
		t.Error("RetouchDefaults must not take an Ideogram model whose licence was not accepted")
	}
	if err := settings.AcceptLicence("ideogram-non-commercial", "t"); err != nil {
		t.Fatal(err)
	}
	only = buildImageModels([]catalogEntry{tIdeogram()}, machine(16384, 32))
	if !only[0].Default {
		t.Errorf("accepted: it may be the default: %+v", only[0])
	}
	r, err := (&Handler{}).retouchOf([]catalogEntry{tIdeogram()}, machine(16384, 32))
	if err != nil {
		t.Fatal(err)
	}
	ms0 := r.ModelSet
	if !ms0.Ideogram || !ms0.Edit || ms0.LLM != "models/q3.gguf" || ms0.LLMVision != "" || ms0.ClipL != "" || ms0.DiffusionModel != "models/i.gguf" || r.Steps != 12 {
		t.Errorf("the Ideogram set: %+v steps %d", ms0, r.Steps)
	}
}

// retouch_engine "ideogram" is taken only when asked for, and the answer says which of the three conditions is missing.
func TestRetouchEngineIdeogramNeedsItInstalledFittingAndAccepted(t *testing.T) {
	isolateLicences(t)
	machineBig := machine(16384, 32)
	h := &Handler{}
	absent, installed := tIdeogram(), tIdeogram()
	absent.Installed = false
	if _, err := h.ideogramRetouch([]catalogEntry{tKontext()}, machineBig); err == nil || !strings.Contains(err.Error(), "not in the catalog") {
		t.Errorf("not in the catalog: %v", err)
	}
	if _, err := h.ideogramRetouch([]catalogEntry{absent}, machineBig); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("not installed: %v", err)
	}
	if _, err := h.ideogramRetouch([]catalogEntry{installed}, machine(4096, 8)); err == nil || !strings.Contains(err.Error(), "does not fit") {
		t.Errorf("too small: %v", err)
	}
	if _, err := h.ideogramRetouch([]catalogEntry{installed}, machineBig); err == nil || !strings.Contains(err.Error(), "has not been accepted") {
		t.Errorf("licence not accepted: %v", err)
	}
	if err := settings.AcceptLicence("ideogram-non-commercial", "t"); err != nil {
		t.Fatal(err)
	}
	r, err := h.ideogramRetouch([]catalogEntry{tKontext(), installed}, machineBig)
	if err != nil || !r.ModelSet.Ideogram || r.Steps != 12 {
		t.Errorf("accepted: %+v %v", r, err)
	}
	if _, err := h.RetouchEngine("midjourney"); err == nil || !strings.Contains(err.Error(), "not one of") {
		t.Errorf("an unknown engine: %v", err)
	}
}

// retouch_engine "kontext" is the best of Kontext and Qwen, never Ideogram, even when Ideogram is ready.
func TestRetouchEngineKontextLeavesIdeogramOut(t *testing.T) {
	isolateLicences(t)
	if err := settings.AcceptLicence("ideogram-non-commercial", "t"); err != nil {
		t.Fatal(err)
	}
	h := genServer(t, []catalogEntry{tIdeogram(), tKontext()})
	if r, err := h.RetouchEngine(""); err != nil || !r.ModelSet.Ideogram {
		t.Errorf("default: %+v %v", r, err)
	}
	if r, err := h.RetouchEngine(RetouchEngineKontext); err != nil || r.ModelSet.Ideogram || !r.ModelSet.Edit {
		t.Errorf("kontext: %+v %v", r, err)
	}
}

// With the Q4 entry missing and the Q8 one installed, the engine takes the Q8; with both, the Q4 (the catalog lists it first).
func TestRetouchEngineIdeogramTakesTheFirstEntryThatCanRun(t *testing.T) {
	isolateLicences(t)
	if err := settings.AcceptLicence("ideogram-non-commercial", "t"); err != nil {
		t.Fatal(err)
	}
	q4, q8 := tIdeogram(), tIdeogram()
	q4.ID, q8.ID = "ideogram-q4", "ideogram-q8"
	q8.Files = servertest.FixtureFiles("model", "i8.gguf", "llm", "q3.gguf", "vae", "f2.safetensors")
	h := &Handler{}
	q4.Installed = false
	r, err := h.ideogramRetouch([]catalogEntry{q4, q8}, machine(16384, 32))
	if err != nil || r.ModelSet.DiffusionModel != "models/i8.gguf" {
		t.Fatalf("only Q8 installed: %+v %v", r, err)
	}
	q4.Installed = true
	if r, err = h.ideogramRetouch([]catalogEntry{q4, q8}, machine(16384, 32)); err != nil || r.ModelSet.DiffusionModel != "models/i.gguf" {
		t.Fatalf("both installed: Q4 first: %+v %v", r, err)
	}
}

// A reference picture of a cast is drawn from a text alone with the model the person picks: Ideogram without the edit wrapper, Kontext and Qwen as they are,
// and one that cannot draw now is refused with its reason before anything is drawn.
func TestPictureModelDefaultsDrawFromATextWithTheModelAsked(t *testing.T) {
	isolateLicences(t)
	cat := []catalogEntry{tQwen(), tKontext(), tIdeogram()}
	m := machine(16384, 32)
	for _, v := range buildImageModels(cat, m) {
		if !v.TextToImage {
			t.Errorf("%s is listed as not drawing from a text", v.ID)
		}
	}
	if _, _, err := pictureModelDefaults(cat, m, tIdeogram().ID); err == nil || !strings.Contains(err.Error(), "ideogram-non-commercial") {
		t.Errorf("Ideogram before its licence is accepted: %v", err)
	}
	if err := settings.AcceptLicence("ideogram-non-commercial", "t"); err != nil {
		t.Fatal(err)
	}
	d, id, err := pictureModelDefaults(cat, m, tIdeogram().ID)
	if err != nil || id != tIdeogram().ID || d.ModelSet == nil || !d.ModelSet.Ideogram || d.ModelSet.Edit {
		t.Errorf("Ideogram draws as a generator, not as an edit: %+v %q %v", d.ModelSet, id, err)
	}
	if w, h, ok := parseRes(d.Resolution); !ok || w != h {
		t.Errorf("a square picture: %q", d.Resolution)
	}
	if d, _, err := pictureModelDefaults(cat, m, tKontext().ID); err != nil || d.ModelSet == nil || !d.ModelSet.Edit || d.ModelSet.ClipL == "" {
		t.Errorf("Kontext keeps its own set: %+v %v", d.ModelSet, err)
	}
	if _, _, err := pictureModelDefaults(cat, m, "nope"); err == nil || !strings.Contains(err.Error(), "image_models") {
		t.Errorf("an id that is not a model: %v", err)
	}
	var bad *PictureModelError
	if _, _, err := pictureModelDefaults(cat, machine(2048, 4), tQwen().ID); !errors.As(err, &bad) {
		t.Errorf("a model that does not fit is a PictureModelError: %v", err)
	}
	noBin := machine(16384, 32)
	noBin.NoIdeogram = true
	if _, _, err := pictureModelDefaults(cat, noBin, tIdeogram().ID); err == nil || !strings.Contains(err.Error(), "SD_VARIANT=ideogram") {
		t.Errorf("without sd-ideogram: %v", err)
	}
}
