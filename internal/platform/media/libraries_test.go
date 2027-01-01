package media

import (
	"os"
	"path/filepath"
	"testing"
)

// A folder with nothing in it becomes a link into the shared place; one with files stays; doing it again changes nothing.
func TestLinkFolders(t *testing.T) {
	root := t.TempDir()
	at := func(p string) string { return filepath.Join(root, filepath.FromSlash(p)) }
	for _, d := range []string{"install/empty", "install/full"} {
		if err := os.MkdirAll(at(d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(at("install/full/a"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	links := []Link{
		{Local: at("install/empty"), Target: at("nas/_library/empty")},
		{Local: at("install/missing/deep"), Target: at("nas/_library/deep")},
		{Local: at("install/full"), Target: at("nas/_library/full")},
	}
	for i := 0; i < 2; i++ {
		kept, err := LinkFolders(links)
		if err != nil {
			t.Fatal(err)
		}
		if len(kept) != 1 || kept[0] != at("install/full") {
			t.Errorf("kept = %v", kept)
		}
	}
	for _, l := range links[:2] {
		if err := os.WriteFile(filepath.Join(l.Local, "x"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(l.Target, "x")); err != nil {
			t.Errorf("%s does not lead to %s", l.Local, l.Target)
		}
	}
	if fi, err := os.Lstat(at("install/full")); err != nil || !fi.IsDir() {
		t.Errorf("the folder with files moved: %v", err)
	}
	if ValidID(LibraryDir) {
		t.Error("a project could take the folder of the libraries")
	}
}

// With a network media directory a project keeps tmp/ on the local disk.
func TestAdoptKeepsTemporariesLocal(t *testing.T) {
	UseLocalTemporaries(true)
	defer UseLocalTemporaries(false)
	root := t.TempDir()
	project, media := filepath.Join(root, "projects", "p"), filepath.Join(root, "nas")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "scenes.yaml"), []byte("a: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Adopt(project, media, "p", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(project, "tmp")); err == nil {
		t.Error("tmp was linked")
	}
	if !IsLinked(project, media, "p", Parts[0]) {
		t.Error("scenes.yaml was not")
	}
	if _, err := os.Stat(filepath.Join(media, "p", "tmp")); err == nil {
		t.Error("tmp was made in the media directory")
	}
}
