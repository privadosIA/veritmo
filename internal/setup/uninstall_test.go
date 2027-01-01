package setup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/launcher"
)

// an install folder with a record: files maps a relative path to its content, items to the paths each lists.
func installFolder(t *testing.T, files map[string]string, items map[string][]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "veritmo")
	rec := Record{Version: 1, Items: map[string]RecordedItem{}}
	st := state{Version: 1, Items: map[string]stateItem{}}
	for rel, body := range files {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for key, paths := range items {
		ri := RecordedItem{At: "2026-12-05T10:00:00Z"}
		for _, p := range paths {
			ri.Files = append(ri.Files, RecordedFile{Path: p, Size: int64(len(files[p]))})
		}
		rec.Items[key] = ri
		st.Items[key] = stateItem{Fingerprint: "x"}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	if err := st.save(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func exists(dir, rel string) bool {
	_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

func TestUninstallEverythingRemovesWhatWasInstalledAndKeepsTheData(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "sentinel.txt") // beside the install, not in it
	if err := os.WriteFile(outside, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := installFolder(t, map[string]string{
		"bin/sd":                        "engine",
		"bin/services/heartmula/a.dll":  "dll",
		"models/sd15.safetensors":       "model",
		"models/my-own.safetensors":     "the person's own model", // in models/ but not installed by the install
		"projects/demo/scenes.yaml":     "project: demo",
		".orchestrator/orchestrator.db": "db",
		"start-veritmo.sh":              "#!/bin/sh",
		"veritmo.log":                   "log",
	}, map[string][]string{
		"archive/sd/metal":          {"bin/sd"},
		"archive/heartmula/managed": {"bin/services/heartmula/a.dll"},
		"model/sd-1-5/":             {"models/sd15.safetensors"},
	})
	plan, err := PlanRemoval(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Everything || len(plan.Items) != 3 || len(plan.Files) != 3 || plan.FreedBytes != int64(len("engine")+len("dll")+len("model")) {
		t.Fatalf("plan: %+v", plan)
	}
	var data []string
	for _, d := range plan.Data {
		data = append(data, d.Path)
	}
	for _, want := range []string{".orchestrator", "projects"} {
		if !contains(data, want) {
			t.Errorf("%s is the person's data and the plan must list it: %v", want, data)
		}
	}
	if contains(data, "models/my-own.safetensors") {
		t.Errorf("a model that was in the folder and Veritmo did not install is never offered as data: %v", data)
	}
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"bin/sd", "bin/services", "models/sd15.safetensors", StateFile, RecordFile, "start-veritmo.sh", "veritmo.log"} {
		if exists(dir, gone) {
			t.Errorf("%s should be gone", gone)
		}
	}
	for _, kept := range []string{"models/my-own.safetensors", "projects/demo/scenes.yaml", ".orchestrator/orchestrator.db"} {
		if !exists(dir, kept) {
			t.Errorf("%s is the person's and must stay", kept)
		}
	}
	if exists(dir, "bin") {
		t.Error("the folders the install made and left empty go too")
	}
	if b, err := os.ReadFile(outside); err != nil || string(b) != "mine" {
		t.Error("a file outside the install folder was touched")
	}
}

func TestUninstallWithDataRemovesTheDataAndTheEmptyFolder(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/sd": "e", "projects/p/x.yaml": "y", "models/own.bin": "z"}, map[string][]string{"archive/sd/metal": {"bin/sd"}})
	plan, _ := PlanRemoval(dir, nil)
	if err := Remove(context.Background(), dir, plan, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err != nil || exists(dir, "projects") || exists(dir, "bin") || !exists(dir, "models/own.bin") {
		t.Errorf("the data goes, the model that was in the folder stays (and so does its folder): %v", err)
	}
}

// the models that were in the folder of models are never deleted by an uninstall, whatever the way and even with the data.
func TestUninstallNeverDeletesTheModelsThatWereAlreadyInTheFolder(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []string
		data bool
	}{{"all", nil, false}, {"all with data", nil, true}, {"only models", []string{"model/sd-1-5/"}, false}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := installFolder(t, map[string]string{
				"bin/sd":                    "engine",
				"models/sd15.safetensors":   "model",
				"models/llm/old.gguf":       "was there",
				"models/my-own.safetensors": "mine",
			}, map[string][]string{"archive/sd/metal": {"bin/sd"}, "model/sd-1-5/": {"models/sd15.safetensors"}})
			plan, err := PlanRemoval(dir, tc.keys)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range plan.Files {
				if f == "models/llm/old.gguf" || f == "models/my-own.safetensors" {
					t.Errorf("the plan lists %s", f)
				}
			}
			for _, d := range plan.Data {
				if strings.HasPrefix(d.Path, "models/") {
					t.Errorf("the plan offers %s as data", d.Path)
				}
			}
			if err := Remove(context.Background(), dir, plan, tc.data && plan.Everything); err != nil {
				t.Fatal(err)
			}
			for _, kept := range []string{"models/llm/old.gguf", "models/my-own.safetensors"} {
				if !exists(dir, kept) {
					t.Errorf("%s was deleted", kept)
				}
			}
			if exists(dir, "models/sd15.safetensors") {
				t.Error("what Veritmo installed goes")
			}
		})
	}
}

func TestRemovingOneItemLeavesTheOthersAndTheirRecord(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/sd": "e", "bin/ffmpeg": "f"}, map[string][]string{"archive/sd/metal": {"bin/sd"}, "archive/ffmpeg/cpu": {"bin/ffmpeg"}})
	plan, err := PlanRemoval(dir, []string{"archive/sd/metal"})
	if err != nil || plan.Everything {
		t.Fatalf("%+v %v", plan, err)
	}
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if exists(dir, "bin/sd") || !exists(dir, "bin/ffmpeg") {
		t.Error("only sd goes")
	}
	rec, _ := LoadRecord(dir)
	if _, still := rec.Items["archive/sd/metal"]; still || len(rec.Items) != 1 {
		t.Errorf("the record follows: %+v", rec.Items)
	}
	if st := loadState(dir); len(st.Items) != 1 {
		t.Errorf("and the state, so that installing it again works: %+v", st.Items)
	}
	if !exists(dir, StateFile) || !exists(dir, RecordFile) {
		t.Error("setup's own files stay while something is installed")
	}
}

func TestAFileThatAnotherItemStillNeedsStays(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/shared.so": "lib", "bin/a": "a"}, map[string][]string{"archive/a/x": {"bin/a", "bin/shared.so"}, "archive/b/x": {"bin/shared.so"}})
	plan, _ := PlanRemoval(dir, []string{"archive/a/x"})
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if exists(dir, "bin/a") || !exists(dir, "bin/shared.so") {
		t.Error("the shared library stays while b needs it")
	}
	var why string
	for _, k := range plan.Kept {
		if k.Path == "bin/shared.so" {
			why = k.Why
		}
	}
	if !strings.Contains(why, "archive/b/x") {
		t.Errorf("and the plan says who needs it: %+v", plan.Kept)
	}
}

func TestAFileChangedAfterTheInstallIsKeptAndReported(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/sd": "engine"}, map[string][]string{"archive/sd/metal": {"bin/sd"}})
	if err := os.WriteFile(filepath.Join(dir, "bin", "sd"), []byte("the person replaced it with another build"), 0o755); err != nil {
		t.Fatal(err)
	}
	plan, _ := PlanRemoval(dir, nil)
	if len(plan.Files) != 0 || len(plan.Kept) != 1 || !strings.Contains(plan.Kept[0].Why, "changed") {
		t.Fatalf("%+v", plan)
	}
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if !exists(dir, "bin/sd") {
		t.Error("a file that is not what was installed is not removed")
	}
}

func TestARecordThatListsAPathOutsideTheFolderNeverRemovesIt(t *testing.T) {
	parent := t.TempDir()
	victim := filepath.Join(parent, "victim.txt")
	if err := os.WriteFile(victim, []byte("do not delete"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "veritmo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := Record{Version: 1, Items: map[string]RecordedItem{"archive/x/y": {Files: []RecordedFile{{Path: "../victim.txt", Size: 13}, {Path: filepath.ToSlash(filepath.Join(parent, "victim.txt")), Size: 1}}}}}
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanRemoval(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Files) != 0 || len(plan.Kept) != 2 {
		t.Fatalf("both paths are refused: %+v", plan)
	}
	// even a plan that was edited to carry the path does not remove it
	plan.Files = []string{"../victim.txt"}
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(victim); err != nil || string(b) != "do not delete" {
		t.Error("a file outside the install folder was removed")
	}
}

func TestALinkIsRemovedAsALinkAndItsTargetStays(t *testing.T) {
	dir := installFolder(t, map[string]string{"real/target.txt": "t"}, map[string][]string{})
	target := filepath.Join(dir, "real", "target.txt")
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "bin", "link")); err != nil {
		t.Skip("no symlinks here")
	}
	rec, _ := LoadRecord(dir)
	rec.Items["archive/l/x"] = RecordedItem{Files: []RecordedFile{{Path: "bin/link", Size: 0}}}
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	plan, _ := PlanRemoval(dir, []string{"archive/l/x"})
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if exists(dir, "bin/link") || !exists(dir, "real/target.txt") {
		t.Error("the link goes, what it points to stays")
	}
}

func TestNoRecordNoRemoval(t *testing.T) {
	dir := t.TempDir()
	if _, err := PlanRemoval(dir, nil); err != ErrNoRecord {
		t.Errorf("a folder without a record: %v", err)
	}
	if err := Remove(context.Background(), dir, RemovalPlan{}, true); err != ErrNoRecord {
		t.Errorf("and nothing is removed from it: %v", err)
	}
}

// Run writes the record, and the record is what an uninstall of a real install reads.
func TestRunRecordsWhatItInstallsAndTheRecordUninstallsIt(t *testing.T) {
	s := newServer(t)
	arc := tarGz(t, entry{"prog", "program", 0o755}, entry{"LICENSES/x.txt", "MIT", 0o644})
	s.set("/a.tar.gz", arc)
	s.set("/m/model.bin", []byte("model bytes"))
	dir := filepath.Join(t.TempDir(), "veritmo")
	items := []Item{
		{Kind: "archive", ID: "tool", Variant: "cpu", URL: s.URL + "/a.tar.gz", SHA256: sum256(arc), Dest: "bin", Features: []string{"f"}},
		{Kind: "model", ID: "m", Dest: "models", Files: []ModelFile{{Name: "model.bin", URL: s.URL + "/m/model.bin"}}},
	}
	if err := Run(context.Background(), planOf(dir, items...), Options{}); err != nil {
		t.Fatal(err)
	}
	rec, ok := LoadRecord(dir)
	if !ok || len(rec.Items) != 2 {
		t.Fatalf("record: %v %+v", ok, rec)
	}
	var paths []string
	for _, it := range rec.Items {
		for _, f := range it.Files {
			paths = append(paths, f.Path)
		}
	}
	for _, want := range []string{"bin/prog", "bin/LICENSES/x.txt", "models/model.bin"} {
		if !contains(paths, want) {
			t.Errorf("%s is not in the record: %v", want, paths)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "projects", "mine.yaml"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanRemoval(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if exists(dir, "bin/prog") || exists(dir, "models/model.bin") || exists(dir, StateFile) {
		t.Error("what the install made is gone")
	}
	if !exists(dir, "projects/mine.yaml") {
		t.Error("the person's project stays")
	}
}

// An install of a version with no record: the models are recognised by where the plan puts them, with nothing downloaded; an archive is installed again.
func TestRunRecordsAnInstallThatHasNoRecord(t *testing.T) {
	s := newServer(t)
	arc := tarGz(t, entry{"prog", "program", 0o755})
	s.set("/a.tar.gz", arc)
	s.set("/m/model.bin", []byte("model bytes"))
	dir := filepath.Join(t.TempDir(), "veritmo")
	items := []Item{
		{Kind: "archive", ID: "tool", Variant: "cpu", URL: s.URL + "/a.tar.gz", SHA256: sum256(arc), Dest: "bin"},
		{Kind: "model", ID: "m", Dest: "models", Files: []ModelFile{{Name: "model.bin", URL: s.URL + "/m/model.bin"}}},
	}
	if err := Run(context.Background(), planOf(dir, items...), Options{}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, RecordFile)); err != nil { // what an older version left: state, files, no record
		t.Fatal(err)
	}
	s.mu.Lock()
	s.hits = map[string]int{}
	s.mu.Unlock()
	if err := Run(context.Background(), planOf(dir, items...), Options{}); err != nil {
		t.Fatal(err)
	}
	if s.count("/m/model.bin") != 0 {
		t.Error("the model is not downloaded again to learn where its files are")
	}
	if s.count("/a.tar.gz") != 1 {
		t.Errorf("the archive is installed again to learn its files: %d", s.count("/a.tar.gz"))
	}
	if rec, ok := LoadRecord(dir); !ok || len(rec.Items) != 2 {
		t.Errorf("both are recorded now: %v %+v", ok, rec)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// The page reads the length of every list of the plan: none of them is null in the JSON.
func TestThePlanOfARemovalHasNoNullList(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/sd": "e"}, map[string][]string{"archive/sd/metal": {"bin/sd"}})
	plan, err := PlanRemoval(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(plan)
	if strings.Contains(string(b), "null") {
		t.Errorf("a list is null: %s", b)
	}
}

// What the benchmark left (reports/, with what the tests made) is the person's, not the installer's: removing everything lists it among their data, keeps it
// unless it is asked for, and deletes it when it is.
func TestRemovingEverythingTreatsTheBenchmarkAsTheirDataAndDeletesItOnRequest(t *testing.T) {
	files := map[string]string{"bin/sd": "e", "reports/outputs/picture.png": "png", "reports/veritmo-benchmark-darwin-arm64-20261205-100000.json": "{}"}
	dir := installFolder(t, files, map[string][]string{"archive/sd/metal": {"bin/sd"}})
	plan, err := PlanRemoval(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	listed := false
	for _, d := range plan.Data {
		listed = listed || strings.HasPrefix(d.Path, "reports")
	}
	if !listed {
		t.Fatalf("the benchmark is listed among their data: %+v", plan.Data)
	}
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if !exists(dir, "reports/outputs/picture.png") || exists(dir, "bin/sd") {
		t.Error("without asking for the data the install goes and the benchmark stays")
	}
	dir2 := installFolder(t, files, map[string][]string{"archive/sd/metal": {"bin/sd"}})
	plan2, _ := PlanRemoval(dir2, nil)
	if err := Remove(context.Background(), dir2, plan2, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir2); err == nil {
		t.Error("asking for the data takes the benchmark too, and the folder ends empty")
	}
}

// The packages bring empty folders (bin/pkgconfig…) that no file lists: an uninstall of everything leaves nothing behind, not even those, and the folder goes.
func TestAnUninstallOfEverythingAlsoRemovesTheEmptyFoldersThePackagesBrought(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/sd": "e"}, map[string][]string{"archive/sd/metal": {"bin/sd"}})
	for _, d := range []string{"bin/pkgconfig", "bin/lib.dylib.dSYM/Contents/Resources", "models/music"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	plan, _ := PlanRemoval(dir, nil)
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err == nil {
		entries, _ := os.ReadDir(dir)
		t.Errorf("the folder is gone: %v", entries)
	}
}

// ... but a file of the person keeps its folders, and the folder of the install with them.
func TestEmptyFoldersGoButAFileOfThePersonKeepsItsOwn(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/sd": "e", "models/own/mine.bin": "mine"}, map[string][]string{"archive/sd/metal": {"bin/sd"}})
	_ = os.MkdirAll(filepath.Join(dir, "bin", "pkgconfig"), 0o755)
	plan, _ := PlanRemoval(dir, nil)
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if !exists(dir, "models/own/mine.bin") {
		t.Error("what the person put there stays")
	}
	if exists(dir, "bin/pkgconfig") {
		t.Error("the empty folder of the package goes")
	}
}

func TestWhatWasInTheFolderBeforeTheInstallIsNeverOfferedAsData(t *testing.T) {
	s := newServer(t)
	s.set("/m/a.gguf", []byte("weights"))
	s.set("/m/b.gguf", []byte("more"))
	dir := t.TempDir()
	for rel, body := range map[string]string{"notas.txt": "mine", "fotos/a.jpg": "photo"} {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := Item{Kind: "model", ID: "a", Dest: "models", Files: modelFiles(s.URL+"/m/a.gguf", "a.gguf")}
	b := Item{Kind: "model", ID: "b", Dest: "models", Files: modelFiles(s.URL+"/m/b.gguf", "b.gguf")}
	if err := Run(context.Background(), planOf(dir, a), Options{}); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), planOf(dir, a, b), Options{}); err != nil { // a second run keeps the list (and does not take models/ for the person's)
		t.Fatal(err)
	}
	rec, _ := LoadRecord(dir)
	if got := strings.Join(rec.Preexisting, ","); got != "fotos,notas.txt" {
		t.Fatalf("preexisting: %q", got)
	}
	if err := os.MkdirAll(filepath.Join(dir, "media"), 0o755); err != nil { // what Veritmo makes later
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "media", "clip.mp4"), []byte("clip"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanRemoval(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range plan.Data {
		if d.Path == "notas.txt" || d.Path == "fotos" {
			t.Errorf("%s was there before Veritmo: it is not offered as its data", d.Path)
		}
	}
	if err := Remove(context.Background(), dir, plan, true); err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{"notas.txt", "fotos/a.jpg"} {
		if !exists(dir, kept) {
			t.Errorf("%s was the person's before the install and must stay", kept)
		}
	}
	for _, gone := range []string{"media", "models", RecordFile, StateFile} {
		if exists(dir, gone) {
			t.Errorf("%s is Veritmo's and goes with the data", gone)
		}
	}
}

func TestRemovingTheDataNeverFollowsALinkOutOfTheFolder(t *testing.T) {
	elsewhere := t.TempDir() // another disk, say
	for _, rel := range []string{"clip.mp4", "deep/x.bin"} {
		abs := filepath.Join(elsewhere, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte("precious"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dir := installFolder(t, map[string]string{"bin/sd": "e"}, map[string][]string{"archive/sd/metal": {"bin/sd"}})
	if err := os.Symlink(elsewhere, filepath.Join(dir, "media")); err != nil { // media/ is a link to another disk
		t.Skipf("no symlinks here: %v", err)
	}
	plan, err := PlanRemoval(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan.Data = append([]DataEntry{{Path: "media/deep/x.bin"}}, plan.Data...) // an entry under the link, handled before the link itself goes
	if err := Remove(context.Background(), dir, plan, true); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"clip.mp4", "deep/x.bin"} {
		if b, err := os.ReadFile(filepath.Join(elsewhere, filepath.FromSlash(rel))); err != nil || string(b) != "precious" {
			t.Errorf("%s is on the other disk: it must be untouched", rel)
		}
	}
	if exists(dir, "media") {
		t.Error("the link itself goes (unlinked)")
	}
}

// The entry of Windows' list of apps goes with an uninstall of everything and only then (removing one item leaves the install, and its entry, in place).
func TestTheEntryOfTheListOfAppsGoesOnlyWithAnUninstallOfEverything(t *testing.T) {
	var removed int
	old := removeUninstallEntry
	removeUninstallEntry = func() { removed++ }
	t.Cleanup(func() { removeUninstallEntry = old })

	dir := installFolder(t, map[string]string{"bin/sd": "e", "models/m.bin": "m"}, map[string][]string{"archive/sd/cuda": {"bin/sd"}, "model/m/": {"models/m.bin"}})
	rec, _ := LoadRecord(dir)
	rec.Registry = `HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Veritmo`
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	part, err := PlanRemoval(dir, []string{"model/m/"})
	if err != nil {
		t.Fatal(err)
	}
	if err := Remove(context.Background(), dir, part, false); err != nil {
		t.Fatal(err)
	}
	if removed != 0 {
		t.Error("removing a model leaves the entry: the install is still there")
	}
	all, err := PlanRemoval(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Remove(context.Background(), dir, all, false); err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Errorf("removing everything takes the entry away: %d", removed)
	}
}

func TestTheLauncherRecordsTheEntryOfTheListOfApps(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/sd": "e"}, map[string][]string{"archive/sd/cuda": {"bin/sd"}})
	f := &fakeEnv{mach: nvidia8GB, dir: dir}
	deps := f.deps(t)
	deps.Launcher = func(string) launcher.Result {
		return launcher.Result{Made: []launcher.Entry{}, Failed: []launcher.Failure{}, Registry: launcher.UninstallKey}
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	s.ensureLauncher(dir, true)
	rec, _ := LoadRecord(dir)
	if rec.Registry != launcher.UninstallKey {
		t.Errorf("the record says the entry was written: %q", rec.Registry)
	}
}

func TestAnInstallThatLacksTheWayToUninstallOfItsSystemIsFound(t *testing.T) {
	mac := func(extra ...string) Record {
		r := Record{Launchers: []launcher.Entry{{Path: "/h/Applications/Veritmo.app"}}}
		for _, e := range extra {
			r.Launchers = append(r.Launchers, launcher.Entry{Path: e})
		}
		return r
	}
	if !missingUninstallEntry(mac()) {
		t.Error("a Mac install made before the app that uninstalls existed lacks it")
	}
	if missingUninstallEntry(mac("/h/Applications/" + launcher.UninstallApp)) {
		t.Error("with the app it lacks nothing")
	}
	win := Record{Launchers: []launcher.Entry{{Path: "/x/Veritmo.lnk"}}}
	if !missingUninstallEntry(win) {
		t.Error("a Windows install without the entry of the list of apps lacks it")
	}
	win.Registry = launcher.UninstallKey
	if missingUninstallEntry(win) {
		t.Error("with the entry it lacks nothing")
	}
	if missingUninstallEntry(Record{Launchers: []launcher.Entry{{Path: "/h/.local/share/applications/veritmo.desktop"}}}) || missingUninstallEntry(Record{}) {
		t.Error("Linux has its action inside the icon, and a record with no icons lacks nothing to add")
	}
}

// A full uninstall also takes the icons that the record does not list (an install of an older version), and says which ones it found and could not take away.
func TestAFullUninstallSweepsTheIconsNothingListsAndSaysWhatStays(t *testing.T) {
	dir := installFolder(t, twoFiles, twoItems)
	var asked string
	old := sweepIcons
	sweepIcons = func(d string, _ []string) ([]string, []launcher.Left) {
		asked = d
		return []string{"/home/a/Applications/Veritmo.app"}, []launcher.Left{{Path: "/home/a/Desktop/Veritmo.app", Reason: "Access denied"}}
	}
	t.Cleanup(func() { sweepIcons = old })
	plan, err := PlanRemoval(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	left, err := RemoveReport(context.Background(), dir, plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if asked != dir {
		t.Errorf("the sweep looks for the icons of this folder: %q", asked)
	}
	if len(left) != 1 || left[0].Path != "/home/a/Desktop/Veritmo.app" || left[0].Why != "Access denied" {
		t.Errorf("what stays is listed with why: %+v", left)
	}
	// removing one item is not an uninstall: no icon is looked for
	dir2 := installFolder(t, twoFiles, twoItems)
	asked = ""
	p2, _ := PlanRemoval(dir2, []string{"model/sd-1-5/"})
	if _, err := RemoveReport(context.Background(), dir2, p2, false); err != nil || asked != "" {
		t.Errorf("one item: %v, looked for icons in %q", err, asked)
	}
}

// What the record lists and was changed afterwards is left and listed, not silently skipped.
func TestAnIconTheRecordListsAndThePersonChangedIsListedAsLeft(t *testing.T) {
	dir := installFolder(t, twoFiles, twoItems)
	icon := filepath.Join(t.TempDir(), "Veritmo.lnk")
	os.WriteFile(icon, []byte("made by the setup"), 0o644)
	e := launcher.Entry{Path: icon, Check: "", SHA256: "0000"} // a hash that is not the file's: it changed
	rec, _ := LoadRecord(dir)
	rec.Launchers = []launcher.Entry{e}
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	plan, _ := PlanRemoval(dir, nil)
	left, err := RemoveReport(context.Background(), dir, plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0].Path != icon || !strings.Contains(left[0].Why, "changed") {
		t.Errorf("%+v", left)
	}
	if _, err := os.Stat(icon); err != nil {
		t.Error("what the person changed stays")
	}
}

// The desktop app has its own icon and entry: the ones an archive install made are taken away, and the record forgets them.
func TestRemoveIconsTakesTheIconsOfAnArchiveInstallAndForgetsThem(t *testing.T) {
	dir := installFolder(t, twoFiles, twoItems)
	icon := filepath.Join(t.TempDir(), "Veritmo.app")
	if err := os.MkdirAll(filepath.Join(icon, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(icon, "Contents", "MacOS", "Veritmo")
	os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755)
	changed := filepath.Join(t.TempDir(), "veritmo.desktop")
	os.WriteFile(changed, []byte("the person's own"), 0o644)
	rec, _ := LoadRecord(dir)
	rec.Launchers = []launcher.Entry{
		{Path: icon, Check: "Contents/MacOS/Veritmo", SHA256: sha256hex(t, exe)},
		{Path: changed, SHA256: "0000"}, // it is not what the setup wrote
	}
	rec.Registry = launcher.UninstallKey
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	entries := 0
	old := removeUninstallEntry
	removeUninstallEntry = func() { entries++ }
	t.Cleanup(func() { removeUninstallEntry = old })

	removed, left, err := RemoveIcons(dir)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 2 || entries != 1 { // the app, and the entry of the list of apps
		t.Errorf("removed %d, entries %d", removed, entries)
	}
	if _, err := os.Stat(icon); err == nil {
		t.Error("the app is still there")
	}
	if len(left) != 1 || left[0].Path != changed {
		t.Errorf("what the person changed stays and is said: %+v", left)
	}
	after, _ := LoadRecord(dir)
	if len(after.Launchers) != 0 || after.Registry != "" || len(after.Items) != len(rec.Items) {
		t.Errorf("the record forgets the icons and keeps the install: %+v", after)
	}
	// again, and in a folder with no record: nothing to do and no error
	if n, _, err := RemoveIcons(dir); err != nil || n != 0 {
		t.Errorf("again: %d %v", n, err)
	}
	if n, l, err := RemoveIcons(t.TempDir()); err != nil || n != 0 || l != nil {
		t.Errorf("no record: %d %v %v", n, l, err)
	}
}

func sha256hex(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
