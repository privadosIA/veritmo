package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func localCatalog() []Model {
	return []Model{
		{ID: "one", Name: "One", SizeBytes: 12, Files: []ModelFile{{Name: "one.safetensors"}}},
		{ID: "many", Name: "Many", SizeBytes: 30, Files: []ModelFile{{Name: "lm.gguf"}, {Name: "vae.gguf"}}},
		{ID: "unsized", Name: "Unsized", Files: []ModelFile{{Name: "u.gguf"}}},
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanSaysWhatTheFolderHasByTheNamesOfTheCatalog(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"one.safetensors":  strings.Repeat("x", 12), // the size of its model: ok
		"lm.gguf":          "half",                  // one of the two files of a model: not complete
		"u.gguf":           "whatever",              // the catalog has no size for it: unchecked
		"mine.safetensors": "a model of mine",       // looks like a model, not in the catalog
		"notes.txt":        "not a model",
	})
	got := ScanModelsFolder(dir, filepath.Join(t.TempDir(), "veritmo"), localCatalog())
	if got.Error != "" || got.Dir != dir {
		t.Fatalf("%+v", got)
	}
	one, ok := got.Local("one")
	if !ok || !one.Complete || one.Files[0].Status != LocalOK {
		t.Errorf("one: %+v", one)
	}
	many, ok := got.Local("many")
	if !ok || many.Complete || len(many.Missing) != 1 || many.Missing[0] != "vae.gguf" {
		t.Errorf("many has only one of its files: %+v", many)
	}
	if u, ok := got.Local("unsized"); !ok || !u.Complete || u.Files[0].Status != LocalUnchecked {
		t.Errorf("a file with no size to check against is used and checked when installing: %+v", u)
	}
	if len(got.Unrecognised) != 1 || got.Unrecognised[0] != "mine.safetensors" {
		t.Errorf("a model that is not in the catalog is named, not used: %v", got.Unrecognised)
	}
}

func TestScanRefusesASizeThatDiffers(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"one.safetensors": "short"})
	one, _ := ScanModelsFolder(dir, "", localCatalog()).Local("one")
	if one.Complete || one.Files[0].Status != LocalDiffers {
		t.Errorf("a file whose size is not the catalog's is not used: %+v", one)
	}
}

func TestScanProblemsOfTheFolder(t *testing.T) {
	inst := filepath.Join(t.TempDir(), "veritmo")
	if err := os.MkdirAll(filepath.Join(inst, "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "afile")
	_ = os.WriteFile(file, []byte("x"), 0o644)
	for name, c := range map[string]struct{ dir, want string }{
		"the install folder itself": {inst, LocalInsideInstall},
		"inside the install":        {filepath.Join(inst, "models"), LocalInsideInstall},
		"does not exist":            {filepath.Join(t.TempDir(), "nope"), LocalNotFound},
		"a file":                    {file, LocalNotAFolder},
		"relative":                  {"models", LocalRelative},
	} {
		if got := ScanModelsFolder(c.dir, inst, localCatalog()); got.Error != c.want || len(got.Models) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := ScanModelsFolder("", inst, localCatalog()); got.Error != "" || got.Dir != "" {
		t.Errorf("no folder chosen is not a problem: %+v", got)
	}
}

func TestThePlanSaysWhatTheFolderSavesAndWhichFeaturesItCompletes(t *testing.T) {
	in := inputs(t, nvidia8GB, 200*gb)
	in.Catalog = catalogModels()
	var sd15 Model
	for _, m := range in.Catalog {
		if m.ID == "sd-1-5" {
			sd15 = m
		}
	}
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, sd15.Files[0].Name))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(sd15.SizeBytes); err != nil { // a sparse file of the size of the model: it takes no room
		f.Close()
		t.Skip("this file system has no sparse files")
	}
	f.Close()
	p := NewPlan(in, Choices{Dir: filepath.Join(t.TempDir(), "veritmo"), Features: []string{"pictures.sd15"}, ModelsDir: dir})
	if p.LocalModels == nil || p.LocalModels.Error != "" {
		t.Fatalf("%+v", p.LocalModels)
	}
	if p.LocalBytes != sd15.SizeBytes {
		t.Errorf("the model does not have to be downloaded: %d, want %d", p.LocalBytes, sd15.SizeBytes)
	}
	if !feature(p, "pictures.sd15").LocalComplete {
		t.Error("the row of the model says the folder has it")
	}
	none := NewPlan(in, Choices{Dir: filepath.Join(t.TempDir(), "veritmo"), Features: []string{"pictures.sd15"}})
	if none.LocalModels != nil || none.LocalBytes != 0 {
		t.Errorf("without a folder there is nothing: %+v", none.LocalModels)
	}
}

// The folder is the person's: a folder that is only read is never written, and one that keeps what is downloaded never replaces a file of theirs.
func TestTheFolderOfThePersonIsOnlyReadOrOnlyAddedTo(t *testing.T) {
	s := newServer(t)
	s.set("/m/have.gguf", []byte("from-the-net"))
	s.set("/m/new.gguf", []byte("fresh"))
	s.set("/m/clash.gguf", []byte("from-the-net"))
	mk := func() (string, string) {
		store := t.TempDir()
		writeFiles(t, store, map[string]string{"have.gguf": "from-the-sto", "clash.gguf": "mine, other size"})
		return store, t.TempDir()
	}
	items := func() []Item {
		return []Item{
			{Kind: "model", ID: "have", Dest: "models", Files: modelFiles(s.URL+"/m/have.gguf", "have.gguf")},
			{Kind: "model", ID: "new", Dest: "models", Files: modelFiles(s.URL+"/m/new.gguf", "new.gguf")},
		}
	}
	// read only
	store, dir := mk()
	if err := Run(context.Background(), planOf(dir, items()...), Options{ModelsDir: store, ModelsDirUse: ModelsDirRead}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "models", "have.gguf")); string(b) != "from-the-sto" {
		t.Errorf("what the folder has is used: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "models", "new.gguf")); string(b) != "fresh" {
		t.Errorf("what it does not have is downloaded: %q", b)
	}
	if _, err := os.Stat(filepath.Join(store, "new.gguf")); err == nil {
		t.Error("a folder that is only read gets nothing written in it")
	}
	// keep: what is downloaded is added; a file of the person's with another content stays
	store, dir = mk()
	clash := Item{Kind: "model", ID: "clash", Dest: "models", Files: modelFiles(s.URL+"/m/clash.gguf", "clash.gguf")}
	if err := Run(context.Background(), planOf(dir, append(items(), clash)...), Options{ModelsDir: store, ModelsDirUse: ModelsDirKeep}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(store, "new.gguf")); string(b) != "fresh" {
		t.Errorf("keep adds what was downloaded: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(store, "clash.gguf")); string(b) != "mine, other size" {
		t.Errorf("a file of the person's is never replaced: %q", b)
	}
}

func TestAFolderThatIsTheInstallsOwnIsNeverRemovedByLinkingIt(t *testing.T) {
	s := newServer(t)
	s.set("/m/m.gguf", []byte("net"))
	dir := t.TempDir()
	store := t.TempDir()
	writeFiles(t, store, map[string]string{"m.gguf": "mine"})
	item := Item{Kind: "model", ID: "m", Dest: "models", Files: modelFiles(s.URL+"/m/m.gguf", "m.gguf")}
	for i := 0; i < 2; i++ { // the second run finds the link of the first: it must not remove it and its twin
		if err := Run(context.Background(), planOf(dir, item), Options{ModelsDir: store, ModelsDirUse: ModelsDirRead}); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(filepath.Join(store, "m.gguf")); string(b) != "mine" {
			t.Fatalf("run %d: the person's file: %q", i, b)
		}
	}
}
