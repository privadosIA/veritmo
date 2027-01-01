package setup

import (
	"context"

	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
)

func writeSized(t *testing.T, p string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Repeat("x", n)), 0o644); err != nil {
		t.Fatal(err)
	}
}

var foundCatalog = []Model{
	{ID: "sd-1-5", Name: "Stable Diffusion 1.5", Files: []ModelFile{{Name: "sd15.safetensors", Size: 100}}},
	{ID: "llm-big", Name: "A big model", Files: []ModelFile{{Name: "big.gguf", Size: 300}}, Dest: "models/llm"},
	{ID: "two-files", Name: "Two files", Files: []ModelFile{{Name: "a.bin", Size: 10}, {Name: "b.bin", Size: 20}}},
}

// The file is there and not empty is not enough: when the catalog knows its size and the size is another, the model is not there (it is cut or it is another).
func TestFound_APresentModelHasTheSizeTheCatalogSays(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "sd15.safetensors"), 99) // one byte short
	if presentIn(dir, "models", foundCatalog[0].Files) {
		t.Fatal("a file of another size is not the model")
	}
	writeSized(t, filepath.Join(dir, "sd15.safetensors"), 100)
	if !presentIn(dir, "models", foundCatalog[0].Files) {
		t.Fatal("the right size is")
	}
	// without a size in the catalog, being there and not empty is what can be said (nothing is read to find out)
	if !presentIn(dir, "models", []ModelFile{{Name: "sd15.safetensors"}}) {
		t.Fatal("no size known: it is there")
	}
	// incomplete is told apart from absent
	writeSized(t, filepath.Join(dir, "a.bin"), 10)
	if st := presenceIn(dir, "models", foundCatalog[2].Files); st != PresenceIncomplete {
		t.Fatalf("one of two files: %s", st)
	}
	if st := presenceIn(dir, "models", foundCatalog[1].Files); st != PresenceAbsent {
		t.Fatalf("%s", st)
	}
}

// The models that were in the folder before Veritmo put anything there are shown apart, never as its own.
func TestFound_TheFolderOfModelsListsWhatWasAlreadyThere(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "sd15.safetensors"), 100)
	writeSized(t, filepath.Join(dir, "llm", "big.gguf"), 300)
	writeSized(t, filepath.Join(dir, "a.bin"), 10) // two-files, half
	writeSized(t, filepath.Join(dir, "mi-lora.safetensors"), 50)
	writeSized(t, filepath.Join(dir, "otro", "x.bin"), 7)
	writeSized(t, filepath.Join(dir, "big2.gguf.partial"), 5) // a download that was cut is not a model
	writeSized(t, filepath.Join(dir, ".veritmo-folder"), 3)
	owned := func(id string) bool { return id == "sd-1-5" }
	f := InspectFound(dir, foundCatalog, owned, 2*time.Second)
	if f == nil || f.Dir != dir {
		t.Fatalf("%+v", f)
	}
	if len(f.Items) != 1 || f.Items[0].ID != "llm-big" || f.Items[0].Name != "A big model" || f.Items[0].SizeBytes != 300 {
		t.Fatalf("the catalog models it did not install: %+v", f.Items)
	}
	if len(f.Incomplete) != 1 || f.Incomplete[0].ID != "two-files" {
		t.Fatalf("a model with a file missing is incomplete: %+v", f.Incomplete)
	}
	if f.OthersCount != 2 || f.OthersBytes != 57 {
		t.Fatalf("the rest is a line: how many and how much: %d files %d bytes", f.OthersCount, f.OthersBytes)
	}
	if f.Note.ES == "" || f.Note.EN == "" || f.Note.ES == f.Note.EN {
		t.Fatalf("it says they are not Veritmo's and uninstalling never deletes them: %+v", f.Note)
	}
	for _, it := range f.Items {
		if it.ID == "sd-1-5" {
			t.Fatal("what Veritmo installed is in the record, not here")
		}
	}
}

// A folder of a network that does not answer does not hang the page: it says so after the time it was given.
func TestFound_AFolderThatDoesNotAnswerDoesNotHangThePage(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "sd15.safetensors"), 100)
	hang := make(chan struct{})
	f := inspectFound(dir, foundCatalog, func(string) bool { return false }, 100*time.Millisecond, func(string) { <-hang })
	if f == nil || !f.Partial || f.Error != "no_answer" {
		t.Fatalf("%+v", f)
	}
	close(hang)
	time.Sleep(100 * time.Millisecond) // the one that was held ends before the folder is removed
	// and a big folder is read quickly (900 files)
	big := t.TempDir()
	for i := 0; i < 900; i++ {
		writeSized(t, filepath.Join(big, "lote", strings.Repeat("a", 1)+string(rune('a'+i%26)), "f"+strings.Repeat("0", i%5)+string(rune('A'+i%26))+".bin"), 3)
	}
	start := time.Now()
	f = InspectFound(big, foundCatalog, func(string) bool { return false }, 3*time.Second)
	if time.Since(start) > 2*time.Second || f == nil || f.Error != "" {
		t.Fatalf("%v %+v", time.Since(start), f)
	}
}

// the management page lists, apart and after drawing itself, what was already in the folder of models, in both languages, and says that uninstalling leaves it.
func TestTheManagementPageListsWhatWasAlreadyInTheFolderOfModels(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/sd": "x", "models/mine.gguf": "12345"}, map[string][]string{"archive/sd/cuda": {"bin/sd"}})
	for name, body := range map[string]string{"a.bin": "0123456789", "b1.bin": "01234"} { // b2.bin is not there: B is incomplete
		if err := os.WriteFile(filepath.Join(dir, "models", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakeEnv{mach: nvidia8GB, dir: dir}
	deps := f.deps(t)
	deps.Catalog = []Model{
		{ID: "m-a", Name: "Modelo A", Files: []ModelFile{{Name: "a.bin", Size: 10}}},
		{ID: "m-b", Name: "Modelo B", Files: []ModelFile{{Name: "b1.bin", Size: 5}, {Name: "b2.bin", Size: 5}}},
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer shutdown(context.Background())
	go serve()
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the manage screen", `document.querySelector('#screen-manage') ? 'yes' : ''`)
	pg.waitFor("the found models", `document.querySelector('#found') ? 'yes' : ''`)
	txt := func() string { return pg.eval(`document.querySelector('#found').innerText`) }
	for _, lang := range []struct{ code, title, note, incomplete, others string }{
		{"es", "Ya estaban en tu carpeta de modelos", "desinstalar nunca los borra", "incompleto", "1 archivos más"},
		{"en", "Already in your folder of models", "uninstalling never deletes them", "incomplete", "1 more files"},
	} {
		pg.click(`[data-lang="` + lang.code + `"]`)
		pg.waitFor("the found models in "+lang.code, `document.querySelector('#found') && document.querySelector('#found h3').innerText.includes(`+"`"+lang.title+"`"+`) ? 'yes' : ''`)
		got := txt()
		for _, want := range []string{lang.title, "Modelo A", "Modelo B", lang.note, lang.incomplete, lang.others} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: the panel lacks %q: %q", lang.code, want, got)
			}
		}
	}
	if pg.eval(`document.querySelector('#screen-manage').innerText.match(/Modelo A/g).length`) != "1" {
		t.Error("the model that was already there is listed once, apart: not among what the install put")
	}
}

// models already downloaded whose program is missing (HeartMuLa on a Proxmox with the models on the NAS): the feature says so and gives what really is left.
func TestPlan_ModelsAlreadyThereAndTheProgramMissing(t *testing.T) {
	in := inputs(t, nvidia8GB, 500*gb)
	var row capability.Row
	for _, r := range in.Table {
		if r.ID == "music.heartmula-3b" {
			row = r
		}
	}
	var models []Model
	for _, id := range serviceModels["music.heartmula-3b"] {
		for _, m := range in.Catalog {
			if m.ID == id && id != "" {
				models = append(models, m)
			}
		}
	}
	if len(models) == 0 {
		t.Fatalf("the row has no catalog model: %+v", row)
	}
	shared, dir := filepath.Join(t.TempDir(), "nas"), filepath.Join(t.TempDir(), "veritmo")
	var want int64
	for _, m := range models {
		rel, _ := modelsRel(modelDest(m))
		for _, f := range m.Files {
			writeSized(t, filepath.Join(shared, rel, f.Name), 3)
		}
		want += m.SizeBytes
	}
	feature := func(p Plan) Feature {
		for _, f := range p.Features {
			if f.ID == "music.heartmula-3b" {
				return f
			}
		}
		t.Fatal("feature missing")
		return Feature{}
	}
	f := feature(NewPlan(in, Choices{Mode: ModeNative, Dir: dir, SharedModels: shared}))
	if !f.ModelsPresent || !f.ProgramMissing || f.ModelsBytes != want || f.RemainingBytes <= 0 || f.RemainingBytes >= want {
		t.Fatalf("the models are there and the program is not: %+v", f)
	}
	// with the programs in the record there is nothing missing
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := Record{Version: 1, Items: map[string]RecordedItem{"archive/heartmula/cuda": {At: "x"}, "archive/libtorch/cuda": {At: "x"}}}
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	f = feature(NewPlan(in, Choices{Mode: ModeNative, Dir: dir, SharedModels: shared}))
	if !f.ModelsPresent || f.ProgramMissing || f.RemainingBytes != 0 {
		t.Errorf("the programs are installed: %+v", f)
	}
	// a model of another size is not there
	for _, m := range models {
		rel, _ := modelsRel(modelDest(m))
		_ = os.Remove(filepath.Join(shared, rel, m.Files[0].Name))
	}
	if f = feature(NewPlan(in, Choices{Mode: ModeNative, Dir: dir, SharedModels: shared})); f.ModelsPresent {
		t.Errorf("a missing file is not «already downloaded»: %+v", f)
	}
}

// in the screen of what to install, a feature whose models are already in the folder says «models already downloaded, the program is missing» in both
// languages, with what is really left to download.
func TestThePageSaysTheModelsAreThereAndTheProgramIsMissing(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/sd": "x"}, map[string][]string{"archive/sd/cuda": {"bin/sd"}})
	f := &fakeEnv{mach: nvidia8GB, dir: dir}
	deps := f.deps(t)
	deps.Catalog = catalogModels()
	for _, m := range deps.Catalog {
		if m.ID != "music-heartmula-3b" {
			continue
		}
		rel, _ := modelsRel(modelDest(m))
		for _, mf := range m.Files {
			writeSized(t, filepath.Join(dir, "models", rel, mf.Name), 3)
		}
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer shutdown(context.Background())
	go serve()
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the manage screen", `document.querySelector('#screen-manage') ? 'yes' : ''`)
	pg.click("#btn-add")
	pg.waitFor("the tier", `document.querySelector('#tier-name') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("how", `document.querySelector('#screen-how') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the what screen", `document.querySelector('[data-models-there="music.heartmula-3b"]') ? 'yes' : ''`)
	for _, lang := range []struct{ code, want string }{{"es", "Modelos ya descargados"}, {"en", "Models already downloaded"}} {
		pg.click(`[data-lang="` + lang.code + `"]`)
		pg.waitFor("the note in "+lang.code, `document.querySelector('[data-models-there="music.heartmula-3b"]').textContent.includes(`+jsString(lang.want)+`) ? 'yes' : ''`)
		txt := pg.eval(`document.querySelector('[data-models-there="music.heartmula-3b"]').textContent`)
		if !strings.Contains(txt, "GB") && !strings.Contains(txt, "MB") {
			t.Errorf("%s: it says what is left: %q", lang.code, txt)
		}
	}
	if pg.eval(`document.querySelector('[data-models-there="pictures.sd15"]') ? 'yes' : ''`) != "" {
		t.Error("only the feature whose models are there says so")
	}
}

// the bundles of a family share their VAE or their text encoder: having the shared file does not make the other model «incomplete», it was never there.
func TestFound_ASharedFileAloneIsNotAnIncompleteModel(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "vae.safetensors"), 5)
	writeSized(t, filepath.Join(dir, "a-main.gguf"), 7)
	cat := []Model{
		{ID: "a", Name: "A", Files: []ModelFile{{Name: "a-main.gguf", Size: 7}, {Name: "vae.safetensors", Size: 5}}},
		{ID: "b", Name: "B", Files: []ModelFile{{Name: "b-main.gguf", Size: 9}, {Name: "vae.safetensors", Size: 5}}},
	}
	f := InspectFound(dir, cat, nil, time.Second)
	if len(f.Items) != 1 || f.Items[0].ID != "a" || len(f.Incomplete) != 0 {
		t.Errorf("A is whole; B has only what it shares with A: %+v", f)
	}
	writeSized(t, filepath.Join(dir, "b-main.gguf"), 4) // now B has a file of its own, of another size
	if f = InspectFound(dir, cat, nil, time.Second); len(f.Incomplete) != 1 || f.Incomplete[0].ID != "b" {
		t.Errorf("%+v", f)
	}
}

// the plan says what the models of the chosen folder do on this machine, with simulated machines; the program that the install brings does not count as missing.
func TestPlan_TheModelsOfTheFolderAreSummarisedForThisMachine(t *testing.T) {
	shared := t.TempDir()
	cat := []Model{
		{ID: "small", Name: "Small", Kind: "model", VRAMMB: 4685, Files: []ModelFile{{Name: "small.safetensors", Size: 10}}},
		{ID: "big", Name: "Big", Kind: "model", VRAMMB: 14336, MinRAMGB: 24, Files: []ModelFile{{Name: "big.safetensors", Size: 10}}},
		{ID: "music", Name: "Music", Kind: "heartmula", Dest: "models/music/heartmula", Files: []ModelFile{{Name: "config.json", Size: 3}}},
		{ID: "cut", Name: "Cut", Kind: "model", VRAMMB: 4000, Files: []ModelFile{{Name: "cut.safetensors", Size: 100}}},
	}
	writeSized(t, filepath.Join(shared, "small.safetensors"), 10)
	writeSized(t, filepath.Join(shared, "big.safetensors"), 10)
	writeSized(t, filepath.Join(shared, "music", "heartmula", "config.json"), 3)
	writeSized(t, filepath.Join(shared, "cut.safetensors"), 40)
	writeSized(t, filepath.Join(shared, "mine.bin"), 1)
	card := func(mb int) machine.GPU {
		return machine.GPU{Vendor: machine.VendorNVIDIA, Name: "RTX", VRAMMB: &mb, Backend: machine.BackendCUDA}
	}
	for _, tc := range []struct {
		name    string
		m       machine.Machine
		ready   int
		unfit   int
		program int
	}{
		{"6 GB card, a container with 20 GB of RAM", machine.Machine{OS: "linux", RAMMB: 20 * 1024, GPUs: []machine.GPU{card(6144)}}, 1, 1, 1},
		{"no card", machine.Machine{OS: "linux", RAMMB: 16 * 1024}, 0, 2, 1},
		{"two cards, the large one counts", machine.Machine{OS: "linux", RAMMB: 64 * 1024, GPUs: []machine.GPU{card(6144), card(24576)}}, 2, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeEnv{mach: tc.m, dir: filepath.Join(t.TempDir(), "veritmo")}
			deps := f.deps(t)
			deps.Catalog = cat
			s, err := New(deps)
			if err != nil {
				t.Fatal(err)
			}
			var p Plan
			s.modelsSummaryPlan(&p, Choices{Dir: f.dir, SharedModels: shared, Features: []string{"pictures.sd15"}}, tc.m)
			if p.FolderChecks == nil || p.FolderChecks.ModelsSummary == nil {
				t.Fatal("no summary")
			}
			sm := p.FolderChecks.ModelsSummary
			if sm.Total != 4 || sm.Ready != tc.ready || sm.Unfit != tc.unfit || sm.NeedProgram != 1 || sm.Incomplete != 1 || sm.Others != 1 {
				t.Errorf("%+v", sm)
			}
			if sm.Text.ES == "" || sm.Text.EN == "" || len(sm.Items) != 4 {
				t.Errorf("%+v", sm)
			}
		})
	}
	// the program is brought by the install: not missing
	f := &fakeEnv{mach: nvidia8GB, dir: filepath.Join(t.TempDir(), "veritmo")}
	deps := f.deps(t)
	deps.Catalog = cat
	s, _ := New(deps)
	var p Plan
	s.modelsSummaryPlan(&p, Choices{Dir: f.dir, SharedModels: shared, Features: []string{"music.heartmula-3b", "pictures.sd15"}}, nvidia8GB)
	if sm := p.FolderChecks.ModelsSummary; sm.NeedProgram != 0 {
		t.Errorf("heartmula is being installed: %+v", sm)
	}
}

// choosing a folder says what its models do on this machine (in both languages), the feature's commercial use is visible, and the address
// /setup/#feature=<id> opens on that feature chosen.
func TestThePageSummarisesTheFolderOfModelsAndOpensOnAFeature(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, dir: filepath.Join(t.TempDir(), "veritmo")}
	deps := f.deps(t)
	deps.Catalog = catalogModels()
	for i := range deps.Catalog {
		if deps.Catalog[i].ID == "sd-1-5" {
			deps.Catalog[i].Kind, deps.Catalog[i].VRAMMB, deps.Catalog[i].Commercial = "model", 4685, "conditions"
		}
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer shutdown(context.Background())
	go serve()
	models := t.TempDir()
	for _, m := range deps.Catalog {
		if m.ID == "sd-1-5" {
			writeSized(t, filepath.Join(models, m.Files[0].Name), 3)
		}
	}
	writeSized(t, filepath.Join(models, "mine.bin"), 1)
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the tier", `document.querySelector('#tier-name') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("how", `document.querySelector('#screen-how') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the folder box", `document.querySelector('#models-dir') ? 'yes' : ''`)
	pg.eval(`(() => { const i = document.querySelector('#models-dir'); i.value = ` + jsString(models) + `; i.dispatchEvent(new Event('change', {bubbles: true})); return 'ok'; })()`)
	pg.waitFor("the summary", `document.querySelector('#models-summary') ? 'yes' : ''`)
	for _, lang := range []struct{ code, want string }{{"es", "1 modelo: 1 listo"}, {"en", "1 model: 1 ready"}} {
		pg.click(`[data-lang="` + lang.code + `"]`)
		pg.waitFor("the summary in "+lang.code, `document.querySelector('#models-summary-line') && document.querySelector('#models-summary-line').textContent.includes(`+jsString(lang.want)+`) ? 'yes' : ''`)
	}
	if pg.eval(`document.querySelector('[data-fit="sd-1-5"]') ? 'yes' : ''`) != "yes" {
		t.Error("the detail lists the model")
	}
	if pg.eval(`document.querySelector('[data-commercial="conditions"]') ? 'yes' : ''`) != "yes" {
		t.Error("the commercial use of the feature is said where it is chosen")
	}
	// the address of a feature opens on it, chosen
	pg2 := launch(t)
	pg2.navigate(url + "#feature=pictures.sdxl")
	pg2.waitFor("the feature chosen", `document.querySelector('[data-feature="pictures.sdxl"]') && document.querySelector('[data-feature="pictures.sdxl"]').checked ? 'yes' : ''`)
}

// Ideogram and the 14B of motion control run on a second build of sd that the page builds on the machine: the folder summary does not take them for ready with only sd.
func TestPlan_TheModelsOfTheSecondBuildOfSdNeedItInTheSummary(t *testing.T) {
	shared := t.TempDir()
	cat := []Model{
		{ID: "image-edit-ideogram-4-6-q4", Name: "Ideogram", Kind: "model", VRAMMB: 12288, Files: []ModelFile{{Name: "ideogram.gguf", Size: 5}}},
		{ID: "sd-1-5", Name: "SD", Kind: "model", VRAMMB: 4685, Files: []ModelFile{{Name: "sd.safetensors", Size: 5}}},
	}
	writeSized(t, filepath.Join(shared, "ideogram.gguf"), 5)
	writeSized(t, filepath.Join(shared, "sd.safetensors"), 5)
	f := &fakeEnv{mach: nvidia8GB, dir: filepath.Join(t.TempDir(), "veritmo")}
	deps := f.deps(t)
	deps.Catalog = cat
	s, _ := New(deps)
	vram := 24576
	big := machine.Machine{OS: "linux", RAMMB: 64 * 1024, GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX", VRAMMB: &vram, Backend: machine.BackendCUDA}}}
	sum := func(features ...string) *capability.Summary {
		var p Plan
		s.modelsSummaryPlan(&p, Choices{Dir: f.dir, SharedModels: shared, Features: features}, big)
		return p.FolderChecks.ModelsSummary
	}
	if sm := sum("pictures.sd15"); sm.NeedProgram != 1 || sm.Ready != 1 {
		t.Errorf("sd alone does not run Ideogram: %+v", sm)
	}
	if sm := sum("pictures.sd15", "retouch.ideogram-4-6-q4"); sm.NeedProgram != 0 {
		t.Errorf("the build is chosen: %+v", sm)
	}
	writeSized(t, filepath.Join(f.dir, "bin", "sd-ideogram"), 1)
	if sm := sum("pictures.sd15"); sm.NeedProgram != 0 {
		t.Errorf("already built: %+v", sm)
	}
}
