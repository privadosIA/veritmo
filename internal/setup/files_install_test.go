package setup

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"veritmo/internal/components"
	"veritmo/internal/music/hyperframes"
	"veritmo/internal/platform/machine"
)

// "Motion graphics (Chrome)" is what the Environment page names for gsap, hyperframes-libs and the browser: choosing it in /setup/ brings all three, and each of
// the two sets of files goes where the server reads it (musicmotion.GSAPFile and hyperframes.LibsDir, from the install folder).
func TestChoosingMotionGraphicsBringsTheBrowserGSAPAndTheBlocksLibraries(t *testing.T) {
	for _, m := range []machine.Machine{noGPU, nvidia8GB, amdWindows} {
		p := NewPlan(inputs(t, m, 50*gb), Choices{Mode: ModeNative, Dir: "/opt/veritmo", Features: []string{"motion.chrome"}})
		for _, id := range []string{"chrome", "gsap", "hyperframes-libs"} {
			if item(p, id) == nil {
				t.Errorf("%s: no %s in the plan for motion.chrome", m.OS, id)
			}
		}
		gsap, libs := item(p, "gsap"), item(p, "hyperframes-libs")
		if gsap == nil || libs == nil {
			continue
		}
		if gsap.Kind != "files" || gsap.Dest != "third_party/gsap" || len(gsap.Files) != 1 || gsap.Files[0].Name != "gsap.min.js" || gsap.Origin != components.OriginUpstream {
			t.Errorf("%s: gsap: %+v", m.OS, gsap)
		}
		if libs.Kind != "files" || libs.Dest != "third_party/hyperframes-libs" || len(libs.Files) != len(hyperframes.Manifest()) {
			t.Errorf("%s: hyperframes-libs: kind %q dest %q, %d files for %d pinned", m.OS, libs.Kind, libs.Dest, len(libs.Files), len(hyperframes.Manifest()))
		}
		if gsap.Size <= 0 || libs.Size <= 0 {
			t.Errorf("%s: sizes %d and %d: the plan adds them to the disk it needs", m.OS, gsap.Size, libs.Size)
		}
		if gsap.Bundled || libs.Bundled {
			t.Errorf("%s: they are downloaded from their owners, not carried by the release archive", m.OS)
		}
	}
}

// Each file of hyperframes-libs goes where hyperframes.Lookup finds it, and is fetched from the address the list pins (Inter's moves under "latest").
func TestTheLibrariesOfTheBlocksGoWhereTheServerLooksForThem(t *testing.T) {
	p := NewPlan(inputs(t, noGPU, 50*gb), Choices{Mode: ModeNative, Dir: "/opt/veritmo", Features: []string{"motion.chrome"}})
	libs := item(p, "hyperframes-libs")
	if libs == nil {
		t.Fatal("no libraries in the plan")
	}
	dir := t.TempDir()
	byName := map[string]ModelFile{}
	for _, f := range libs.Files {
		byName[f.Name] = f
	}
	moved := 0
	for _, l := range hyperframes.Manifest() {
		want, ok := hyperframes.File(dir, l.URL)
		if !ok {
			t.Fatalf("%s has no file", l.URL)
		}
		rel, _ := filepath.Rel(dir, want)
		f, ok := byName[filepath.ToSlash(rel)]
		if !ok {
			t.Errorf("%s: the plan puts no file at %s", l.URL, rel)
			continue
		}
		if f.SHA256 != l.SHA256 || f.URL != l.Source {
			t.Errorf("%s: the plan has %s from %s", l.URL, f.SHA256, f.URL)
		}
		if l.Source != l.URL {
			moved++
		}
	}
	if moved == 0 {
		t.Error("Inter is pinned to a version: its address is not the @latest one a page asks for")
	}
}

func TestRunInstallsASetOfPinnedFilesAndDoesNotDownloadWhatIsThere(t *testing.T) {
	s := newServer(t)
	a, b := []byte("/* gsap */ var gsap={};"), []byte("woff2 bytes")
	s.set("/npm/gsap.min.js", a)
	s.set("/fonts/inter-500.woff2", b)
	dir := t.TempDir()
	it := Item{Kind: "files", ID: "hyperframes-libs", Variant: "cpu", Dest: "third_party/hyperframes-libs", Origin: components.OriginUpstream, Files: []ModelFile{
		{Name: "cdn.example/npm/gsap@3/dist/gsap.min.js", URL: s.URL + "/npm/gsap.min.js", SHA256: sum256(a)},
		{Name: "cdn.example/fontsource/inter@latest/latin-500-normal.woff2", URL: s.URL + "/fonts/inter-500.woff2", SHA256: sum256(b), Size: int64(len(b))},
	}}
	got, progress := events()
	if err := Run(context.Background(), planOf(dir, it), Options{Progress: progress}); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "third_party", "hyperframes-libs")
	for name, want := range map[string][]byte{"cdn.example/npm/gsap@3/dist/gsap.min.js": a, "cdn.example/fontsource/inter@latest/latin-500-normal.woff2": b} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if body, err := os.ReadFile(path); err != nil || string(body) != string(want) {
			t.Errorf("%s: %q, %v", name, body, err)
		}
		if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi != nil && fi.Mode().Perm()&0o111 != 0 {
			t.Errorf("%s is a script or a font, not a program: %v", name, fi.Mode())
		}
	}
	if ph := phases(*got, "files/hyperframes-libs/cpu"); len(ph) == 0 || ph[len(ph)-1] != "done" {
		t.Errorf("phases: %v", ph)
	}
	rec, ok := LoadRecord(dir)
	if !ok || len(rec.Items["files/hyperframes-libs/cpu"].Files) != 2 {
		t.Errorf("the record lists the files so that uninstalling removes them: %+v", rec.Items)
	}
	// the same plan again downloads nothing, and neither does one whose record of progress was lost: a file that is there with its hash stays
	if err := Run(context.Background(), planOf(dir, it), Options{}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, StateFile)); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), planOf(dir, it), Options{}); err != nil {
		t.Fatal(err)
	}
	if n := s.count("/npm/gsap.min.js") + s.count("/fonts/inter-500.woff2"); n != 2 {
		t.Errorf("%d downloads for 2 files", n)
	}
}

func TestRunDownloadsAgainAFileOfASetThatWasChangedOnTheDisk(t *testing.T) {
	s := newServer(t)
	a := []byte("the real file")
	s.set("/a.js", a)
	dir := t.TempDir()
	it := Item{Kind: "files", ID: "gsap", Variant: "cpu", Dest: "third_party/gsap", Files: []ModelFile{{Name: "gsap.min.js", URL: s.URL + "/a.js", SHA256: sum256(a)}}}
	target := filepath.Join(dir, "third_party", "gsap", "gsap.min.js")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("cut in half"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), planOf(dir, it), Options{}); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(target); string(body) != string(a) {
		t.Errorf("a file that does not match its hash is replaced, not kept: %q", body)
	}
}

func TestRunNeverPutsInPlaceAFileOfASetWhoseHashDoesNotMatch(t *testing.T) {
	s := newServer(t)
	s.set("/a.js", []byte("not what was pinned"))
	dir := t.TempDir()
	it := Item{Kind: "files", ID: "gsap", Variant: "cpu", Dest: "third_party/gsap", Files: []ModelFile{{Name: "gsap.min.js", URL: s.URL + "/a.js", SHA256: sum256([]byte("what was pinned"))}}}
	err := Run(context.Background(), planOf(dir, it), Options{})
	if err == nil || !strings.Contains(err.Error(), "hash") {
		t.Fatalf("a file that does not match its SHA-256: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "third_party", "gsap", "gsap.min.js")); err == nil {
		t.Error("a file that does not match was installed")
	}
	if _, ok := loadState(dir).Items["files/gsap/cpu"]; ok {
		t.Error("an item that failed is not recorded as installed")
	}
}

func TestRunRefusesAFileOfASetWithNoHashOrThatLeavesItsFolder(t *testing.T) {
	s := newServer(t)
	s.set("/a.js", []byte("x"))
	dir := t.TempDir()
	err := Run(context.Background(), planOf(dir, Item{Kind: "files", ID: "gsap", Variant: "cpu", Dest: "third_party/gsap", Files: []ModelFile{{Name: "gsap.min.js", URL: s.URL + "/a.js"}}}), Options{})
	if err == nil || !strings.Contains(err.Error(), "no SHA-256") {
		t.Errorf("no hash: %v", err)
	}
	err = Run(context.Background(), planOf(dir, Item{Kind: "files", ID: "gsap", Variant: "cpu", Dest: "third_party/gsap", Files: []ModelFile{{Name: "../../bin/evil", URL: s.URL + "/a.js", SHA256: sum256([]byte("x"))}}}), Options{})
	if err == nil {
		t.Error("a file that writes outside its folder was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "evil")); err == nil {
		t.Error("it was written")
	}
	if s.count("/a.js") != 0 {
		t.Error("nothing is downloaded for either")
	}
}

// The libraries of the HyperFrames blocks include a font whose path is over two hundred characters: the file it is downloaded into is not named after the
// whole path, or the name is longer than the 255 bytes a file name may have and the install stops there.
func TestRunInstallsAFileWhoseWholePathIsTooLongForOneFileName(t *testing.T) {
	s := newServer(t)
	b := []byte("woff2")
	s.set("/f.woff2", b)
	dir := t.TempDir()
	long := "fonts.gstatic.com/s/robotoflex/v31/" + strings.Repeat("NaNeepOXO_NexZs0b5Qrz", 10) + ".woff2"
	it := Item{Kind: "files", ID: "hyperframes-libs", Variant: "cpu", Dest: "third_party/hyperframes-libs", Files: []ModelFile{{Name: long, URL: s.URL + "/f.woff2", SHA256: sum256(b)}}}
	if err := Run(context.Background(), planOf(dir, it), Options{}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "third_party", "hyperframes-libs", filepath.FromSlash(long))); err != nil || string(got) != "woff2" {
		t.Errorf("%q, %v", got, err)
	}
}
