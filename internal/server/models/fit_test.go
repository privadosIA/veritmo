package models

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
)

func box(ramGB int, cards ...int) machine.Machine {
	m := machine.Machine{OS: "linux", Arch: "amd64", RAMMB: ramGB * 1024, Cores: 8}
	for _, c := range cards {
		mb := c
		m.GPUs = append(m.GPUs, machine.GPU{Vendor: machine.VendorNVIDIA, Name: "RTX", VRAMMB: &mb, Backend: machine.BackendCUDA})
	}
	return m
}

// installFully puts every file of an entry where the server looks, with the size the catalog gives (sparse: nothing is written).
func installFully(t *testing.T, s *testServer, id string) catalogEntry {
	t.Helper()
	e := catalogEntryByID(t, id)
	k, _ := FindKind(e.Kind)
	for _, f := range e.Files {
		p := filepath.Join(s.KindDir(k), f.Name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		w, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Truncate(max(e.WantedSize(f), 1)); err != nil {
			t.Fatal(err)
		}
		w.Close()
	}
	return e
}

func fitOfCatalog(t *testing.T, s *testServer, id string) *capability.Fit {
	t.Helper()
	rec := call(s.Handler(), "GET", "/api/assets/catalog", "")
	var out struct{ Entries []catalogEntry }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	for _, e := range out.Entries {
		if e.ID == id {
			if e.Fit == nil {
				t.Fatalf("%s has no fit", id)
			}
			return e.Fit
		}
	}
	t.Fatalf("%s not listed", id)
	return nil
}

func codes(f *capability.Fit) []string {
	var out []string
	for _, r := range f.Reasons {
		out = append(out, r.Code)
	}
	return out
}

func has(f *capability.Fit, code string) *capability.FitReason {
	for i := range f.Reasons {
		if f.Reasons[i].Code == code {
			return &f.Reasons[i]
		}
	}
	return nil
}

func TestFit_TheCatalogSaysWhatEachModelDoesOnThisMachine(t *testing.T) {
	isolateSettings(t)
	s := newAssetServer(t)
	s.look = func(n string) (string, error) { return "/bin/" + n, nil }
	installFully(t, s, "sd-1-5")
	installFully(t, s, "image-edit-flux-kontext-q4")

	s.machine = box(32, 12288)
	if f := fitOfCatalog(t, s, "sd-1-5"); f.Status != capability.FitReady {
		t.Errorf("sd 1.5 on a 12 GB card: %+v", f)
	}
	if f := fitOfCatalog(t, s, "image-edit-flux-kontext-q4"); f.Status != capability.FitReady {
		t.Errorf("kontext (8 GB, 16 GB of RAM) on 32 GB and a 12 GB card: %+v", f)
	}

	// the card is small: kontext does not fit, and says what it needs and what the largest card has
	s.machine = box(32, 6144)
	f := fitOfCatalog(t, s, "image-edit-flux-kontext-q4")
	r := has(f, capability.ReasonNoVRAM)
	if f.Status != capability.FitUnfit || r == nil || r.Detail["needed_gb"] != float64(8) || r.Detail["largest_gb"] != float64(6) || r.Text.ES == "" || r.Text.EN == "" {
		t.Errorf("a 6 GB card: %+v", f)
	}
	// total memory counts, not what is free; a container's limit is the machine's RAM here
	s.machine = box(12, 12288)
	if f := fitOfCatalog(t, s, "image-edit-flux-kontext-q4"); f.Status != capability.FitUnfit || has(f, capability.ReasonNoRAM) == nil || has(f, capability.ReasonNoRAM).Detail["have_gb"] != float64(12) {
		t.Errorf("12 GB of RAM: %+v", f)
	}
	// all the reasons, in reading order, when there are several
	s.look = func(n string) (string, error) { return "", os.ErrNotExist }
	s.machine = box(8, 4096)
	f = fitOfCatalog(t, s, "image-edit-flux-kontext-q4")
	got := codes(f)
	if len(got) < 3 || got[0] != capability.ReasonMissingProgram || got[1] != capability.ReasonNoRAM || got[2] != capability.ReasonNoVRAM {
		t.Errorf("program, then RAM, then video memory: %v", got)
	}
	if p := has(f, capability.ReasonMissingProgram); p == nil || p.Detail["setup_feature"] == "" || p.Detail["program"] != "sd" {
		t.Errorf("the missing program says which feature of /setup/ installs it: %+v", p)
	}
}

func TestFit_APackageWithAFileOfAnotherSizeIsIncomplete(t *testing.T) {
	s := newAssetServer(t)
	s.look = func(n string) (string, error) { return "/bin/" + n, nil }
	s.machine = box(32, 12288)
	e := installFully(t, s, "lora-lcm-sd15")
	k, _ := FindKind(e.Kind)
	if err := os.Truncate(filepath.Join(s.KindDir(k), e.Files[0].Name), 10); err != nil {
		t.Fatal(err)
	}
	f := fitOfCatalog(t, s, "lora-lcm-sd15")
	r := has(f, capability.ReasonIncompleteFile)
	if f.Status != capability.FitUnfit || r == nil || len(r.Detail["files"].([]any)) != 1 {
		t.Errorf("%+v", f)
	}
}

func TestFit_AServiceWithoutItsProgramSaysSo(t *testing.T) {
	s := newAssetServer(t)
	s.machine = box(64, 24576)
	installFully(t, s, "music-heartmula-3b")
	s.serviceGone = map[string]bool{"heartmula": true}
	f := fitOfCatalog(t, s, "music-heartmula-3b")
	if p := has(f, capability.ReasonMissingProgram); f.Status != capability.FitUnfit || p == nil || p.Detail["setup_feature"] != "music.heartmula-3b" {
		t.Errorf("the models are there and the program is not: %+v", f)
	}
	s.serviceGone = nil
	if f := fitOfCatalog(t, s, "music-heartmula-3b"); has(f, capability.ReasonMissingProgram) != nil {
		t.Errorf("%+v", f)
	}
}

func TestFit_AFileOfThePersonsOwnIsUnknownAndNeverReady(t *testing.T) {
	s := newAssetServer(t)
	s.look = func(n string) (string, error) { return "/bin/" + n, nil }
	s.machine = box(64, 24576) // the best machine there is: still unknown
	installFully(t, s, "sd-1-5")
	writeAsset(t, s, "model", "my-own.safetensors", 4)
	rec := call(s.Handler(), "GET", "/api/assets", "")
	var out struct {
		Kinds []kindListing `json:"kinds"`
	}
	type withFit struct {
		Name      string          `json:"name"`
		CatalogID string          `json:"catalog_id"`
		Fit       *capability.Fit `json:"fit"`
	}
	var raw struct {
		Kinds []struct {
			Kind   string    `json:"kind"`
			Assets []withFit `json:"assets"`
		} `json:"kinds"`
	}
	_ = out
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	seen := map[string]withFit{}
	for _, k := range raw.Kinds {
		if k.Kind == "model" {
			for _, a := range k.Assets {
				seen[a.Name] = a
			}
		}
	}
	own, sd := seen["my-own.safetensors"], seen["v1-5-pruned-emaonly.safetensors"]
	if own.Fit == nil || own.Fit.Status != capability.FitUnknown || own.CatalogID != "" || own.Fit.Reasons[0].Code != capability.ReasonUnknown {
		t.Errorf("a model of the person's own: %+v", own)
	}
	if sd.Fit == nil || sd.Fit.Status != capability.FitReady || sd.CatalogID != "sd-1-5" {
		t.Errorf("a catalog model: %+v", sd)
	}
}

// a model that was already in the folder never went through the screen of its licence: it is said, and it changes nothing of what works
func TestFit_ALicenceNotAcceptedIsAWarningNotAStatus(t *testing.T) {
	isolateSettings(t)
	s := newAssetServer(t)
	s.look = func(n string) (string, error) { return "/bin/" + n, nil }
	s.machine = box(64, 24576)
	e := installFully(t, s, h3LoRA)
	if e.Licence == nil || e.Licence.ID == "" {
		t.Skip("the entry has no licence that needs accepting")
	}
	f := fitOfCatalog(t, s, h3LoRA)
	r := has(f, capability.ReasonLicence)
	if r == nil || r.Severity != capability.SevWarn || r.Detail["licence_id"] != e.Licence.ID || r.Detail["commercial"] == "" {
		t.Fatalf("%+v", f)
	}
	if f.Status == capability.FitUnfit {
		t.Errorf("the licence does not block: %+v", f)
	}
}

// Ideogram 4.6 and the 14B of motion control run on bin/sd-ideogram, not on sd: with only sd they cannot work, and each says which feature brings its program.
func TestFit_TheModelsThatRunOnAnotherBuildOfSdAreNotReadyWithPlainSd(t *testing.T) {
	s := newAssetServer(t)
	s.machine = box(64, 24576)
	s.look = func(n string) (string, error) {
		if n == "sd-ideogram" {
			return "", os.ErrNotExist
		}
		return "/bin/" + n, nil
	}
	for id, feature := range map[string]string{
		"image-edit-ideogram-4-6-q4":            "retouch.ideogram-4-6-q4",
		"image-edit-ideogram-4-6-q8":            "retouch.ideogram-4-6-q8",
		"video-wan-vace-fun-14b-motion-control": "video.wan-vace-fun-14b-motion-control",
	} {
		installFully(t, s, id)
		f := fitOfCatalog(t, s, id)
		p := has(f, capability.ReasonMissingProgram)
		if f.Status != capability.FitUnfit || p == nil || p.Detail["program"] != "sd-ideogram" || p.Detail["setup_feature"] != feature {
			t.Errorf("%s with plain sd: %+v", id, f)
		}
	}
	// a plain sd model is still ready on the same machine, and its feature is its own, not the first of its kind
	installFully(t, s, "video-animatediff-sd15-v3")
	if f := fitOfCatalog(t, s, "video-animatediff-sd15-v3"); f.Status != capability.FitReady {
		t.Errorf("%+v", f)
	}
	s.look = func(n string) (string, error) { return "", os.ErrNotExist }
	if p := has(fitOfCatalog(t, s, "video-ltx-2-3-distilled-q4"), capability.ReasonMissingProgram); p == nil || p.Detail["setup_feature"] != "video.ltx23-q4" {
		t.Errorf("the feature of the model is its own: %+v", p)
	}
	// with the program built, the 14B still lacks somebody to check the age
	s.look = func(n string) (string, error) { return "/bin/" + n, nil }
	s.noJudge = true
	f := fitOfCatalog(t, s, "video-wan-vace-fun-14b-motion-control")
	if f.Status != capability.FitUnfit || has(f, capability.ReasonAgeJudge) == nil || has(f, capability.ReasonMissingProgram) != nil {
		t.Errorf("no age judge: %+v", f)
	}
	s.noJudge = false
	if f := fitOfCatalog(t, s, "video-wan-vace-fun-14b-motion-control"); f.Status != capability.FitReady {
		t.Errorf("with the program and the judge: %+v", f)
	}
}

// the models of vision are served by the vision service, which has its own program.
func TestFit_TheModelsOfVisionNeedTheVisionService(t *testing.T) {
	s := newAssetServer(t)
	s.machine = box(8)
	s.serviceGone = map[string]bool{"videovision": true}
	installFully(t, s, "vision-age-check")
	f := fitOfCatalog(t, s, "vision-age-check")
	p := has(f, capability.ReasonMissingProgram)
	if f.Status != capability.FitUnfit || p == nil || p.Detail["program"] != "videovision" || p.Detail["setup_feature"] != "pictures.age-check" {
		t.Errorf("%+v", f)
	}
	s.serviceGone = nil
	if f := fitOfCatalog(t, s, "vision-age-check"); f.Status != capability.FitReady {
		t.Errorf("%+v", f)
	}
}

// assetsOf lists GET /api/assets as the screen reads it: by kind, each asset with its catalog entry, its status and, in a package, what it is part of.
func assetsOf(t *testing.T, s *testServer, kind string) []struct {
	Name      string          `json:"name"`
	CatalogID string          `json:"catalog_id"`
	PartOf    string          `json:"part_of"`
	Fit       *capability.Fit `json:"fit"`
} {
	t.Helper()
	rec := call(s.Handler(), "GET", "/api/assets", "")
	var raw struct {
		Kinds []struct {
			Kind   string `json:"kind"`
			Assets []struct {
				Name      string          `json:"name"`
				CatalogID string          `json:"catalog_id"`
				PartOf    string          `json:"part_of"`
				Fit       *capability.Fit `json:"fit"`
			} `json:"assets"`
		} `json:"kinds"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, k := range raw.Kinds {
		if k.Kind == kind {
			return k.Assets
		}
	}
	t.Fatalf("no kind %s", kind)
	return nil
}

// A file that several models share (the VAE of Wan) says what the best of them does here, not what the first one that names it does: the 14B does not fit an
// 8 GB card, the 1.3B that uses the same VAE does.
func TestFit_ASharedFileTakesTheBestStatusOfTheModelsThatUseIt(t *testing.T) {
	s := newAssetServer(t)
	s.look = func(n string) (string, error) { return "/bin/" + n, nil }
	s.machine = box(32, 8192)
	installFully(t, s, "video-wan-2-2-i2v-a14b-q4")
	installFully(t, s, "video-wan-vace-1-3b-motion-control")
	if f := fitOfCatalog(t, s, "video-wan-2-2-i2v-a14b-q4"); f.Status != capability.FitUnfit {
		t.Fatalf("the 14B does not fit 8 GB: %+v", f)
	}
	var vae bool
	for _, a := range assetsOf(t, s, "video") {
		if a.Name == "wan_2.1_vae.safetensors" {
			vae = true
			if a.Fit == nil || a.Fit.Status == capability.FitUnfit {
				t.Errorf("the shared VAE is not \"will not work\" when a model that uses it is ready: %+v (of %s)", a.Fit, a.CatalogID)
			}
		}
	}
	if !vae {
		t.Fatal("the VAE is listed")
	}
}

// HeartMuLa and DiffRhythm 2 say what they ask for in their data (the video memory their description gives), so they are not "we do not know"; and a package
// gives its status once, in its first file: the README and the configuration files point to the package.
func TestFit_AServicePackageHasItsMemoryAndItsStatusOnce(t *testing.T) {
	s := newAssetServer(t)
	s.machine = box(64, 8192)
	installFully(t, s, "music-heartmula-3b")
	writeAsset(t, s, "heartmula", "README.md", 4)
	if f := fitOfCatalog(t, s, "music-heartmula-3b"); f.Status != capability.FitUnfit || has(f, capability.ReasonNoVRAM) == nil {
		t.Errorf("10 GB of video memory on an 8 GB card: %+v", f)
	}
	s.machine = box(64, 12288)
	if f := fitOfCatalog(t, s, "music-heartmula-3b"); f.Status == capability.FitUnknown || has(f, capability.ReasonNoVRAM) != nil {
		t.Errorf("it fits a 12 GB card: %+v", f)
	}
	installFully(t, s, "music-diffrhythm2")
	s.machine = box(64, 6144)
	if f := fitOfCatalog(t, s, "music-diffrhythm2"); has(f, capability.ReasonNoVRAM) == nil {
		t.Errorf("8 GB of video memory on a 6 GB card: %+v", f)
	}
	for kind, id := range map[string]string{"heartmula": "music-heartmula-3b", "diffrhythm2": "music-diffrhythm2"} {
		withFit, parts := 0, 0
		for _, a := range assetsOf(t, s, kind) {
			if a.CatalogID != id {
				t.Errorf("%s: %s belongs to the package: %q", kind, a.Name, a.CatalogID)
			}
			if a.Fit != nil {
				withFit++
			}
			if a.PartOf == id {
				parts++
				if a.Fit != nil {
					t.Errorf("%s: %s is part of the package and carries no status of its own", kind, a.Name)
				}
			}
		}
		if withFit != 1 || parts == 0 {
			t.Errorf("%s: the status once (%d) and the rest pointing to it (%d)", kind, withFit, parts)
		}
	}
}

// A LoRA carries what its base model needs: it is not "we do not know", and it does not fit where the model does not.
func TestFit_ALoRACarriesTheRequirementsOfItsBaseModel(t *testing.T) {
	s := newAssetServer(t)
	s.look = func(n string) (string, error) { return "/bin/" + n, nil }
	installFully(t, s, "lora-lcm-sdxl")
	s.machine = box(32, 4096)
	if f := fitOfCatalog(t, s, "lora-lcm-sdxl"); f.Status != capability.FitUnfit || has(f, capability.ReasonNoVRAM) == nil {
		t.Errorf("SDXL needs 10 GB of video memory, and so does its LoRA: %+v", f)
	}
	s.machine = box(32, 12288)
	if f := fitOfCatalog(t, s, "lora-lcm-sdxl"); f.Status != capability.FitReady {
		t.Errorf("on a card that fits SDXL: %+v", f)
	}
}

// 24 GB of RAM for MiniMax H3 and LTX are "prudent", not a measured minimum: with less RAM the model is tight ("it may not run"), not "does not fit". What is
// measured still blocks.
func TestFit_AdvisedRAMIsTightAndMeasuredRAMStillBlocks(t *testing.T) {
	s := newAssetServer(t)
	s.look = func(n string) (string, error) { return "/bin/" + n, nil }
	s.machine = box(16, 24576)
	for _, id := range []string{"video-minimax-h3-ref2va-q4", "video-ltx-2-3-distilled-q4"} {
		installFully(t, s, id)
		f := fitOfCatalog(t, s, id)
		r := has(f, capability.ReasonRAMAdvised)
		if f.Status != capability.FitTight || r == nil || has(f, capability.ReasonNoRAM) != nil || r.Severity != capability.SevWarn {
			t.Errorf("%s with 16 GB of RAM: %+v", id, f)
		}
	}
	s.machine = box(32, 24576)
	if f := fitOfCatalog(t, s, "video-ltx-2-3-distilled-q4"); has(f, capability.ReasonRAMAdvised) != nil {
		t.Errorf("with the RAM it is advised: %+v", f)
	}
	// Qwen-Image-Edit's 24 GB is what sd needs (it copies the model into RAM): that one is measured
	s.machine = box(16, 24576)
	installFully(t, s, "image-edit-qwen-image-edit-q4")
	if f := fitOfCatalog(t, s, "image-edit-qwen-image-edit-q4"); f.Status != capability.FitUnfit || has(f, capability.ReasonNoRAM) == nil {
		t.Errorf("a measured minimum of RAM blocks: %+v", f)
	}
}

// The two ONNX models of the vision service sit in models/video: listed there, they are the vision entries' and not "we do not know". They need their service
// and run on the processor, so with it they are ready on a machine with no card.
func TestFit_TheVisionModelsListedInTheVideoFolderAreKnown(t *testing.T) {
	s := newAssetServer(t)
	s.machine = box(16)
	installFully(t, s, "vision-video-edit")
	s.serviceGone = map[string]bool{"videovision": true}
	for _, a := range assetsOf(t, s, "video") {
		if a.Fit == nil || a.Fit.Status == capability.FitUnknown || a.CatalogID == "" {
			t.Errorf("%s: %+v (%q)", a.Name, a.Fit, a.CatalogID)
		}
		if has(a.Fit, capability.ReasonMissingProgram) == nil {
			t.Errorf("%s: its service is missing: %+v", a.Name, a.Fit)
		}
	}
	s.serviceGone = nil
	for _, a := range assetsOf(t, s, "video") {
		if a.Fit == nil || a.Fit.Status != capability.FitReady {
			t.Errorf("%s runs on the processor, with its service: %+v", a.Name, a.Fit)
		}
	}
}

// The text names the feature by its title, never by its id.
func TestFit_AMissingProgramNamesTheFeatureByItsTitle(t *testing.T) {
	s := newAssetServer(t)
	s.look = func(n string) (string, error) {
		if n == "sd-ideogram" {
			return "", os.ErrNotExist
		}
		return "/bin/" + n, nil
	}
	s.machine = box(64, 24576)
	installFully(t, s, "video-wan-vace-fun-14b-motion-control")
	f := fitOfCatalog(t, s, "video-wan-vace-fun-14b-motion-control")
	r := has(f, capability.ReasonMissingProgram)
	if r == nil || strings.Contains(r.Text.ES, "video.wan") || strings.Contains(r.Text.EN, "video.wan") || !strings.Contains(r.Text.ES, "«") || r.Detail["setup_feature"] != "video.wan-vace-fun-14b-motion-control" {
		t.Errorf("%+v", r)
	}
}
