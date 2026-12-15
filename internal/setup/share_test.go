package setup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func writeSvc(t *testing.T, dir, svc, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, svc, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func sameInode(t *testing.T, a, b string) bool {
	t.Helper()
	ia, _ := os.Stat(a)
	ib, _ := os.Stat(b)
	return os.SameFile(ia, ib)
}

func TestShareServiceFiles_LinksTheIdenticalFilesOnly(t *testing.T) {
	dir := t.TempDir()
	runtime := bytes.Repeat([]byte("coreclr"), 5000) // 35 KB
	other := bytes.Repeat([]byte("CORECLR"), 5000)   // same name and size, other bytes
	a := writeSvc(t, dir, "heartmula", "libcoreclr.so", runtime)
	b := writeSvc(t, dir, "lionclap", "libcoreclr.so", runtime)
	c := writeSvc(t, dir, "triposr", "libcoreclr.so", other)
	d := writeSvc(t, dir, "triposr", "sub/System.dll", runtime) // another name: not the same file
	small1 := writeSvc(t, dir, "heartmula", "appsettings.json", []byte(`{"a":1}`))
	small2 := writeSvc(t, dir, "lionclap", "appsettings.json", []byte(`{"a":1}`))

	linked, saved, err := shareServiceFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if linked != 1 || saved != int64(len(runtime)) {
		t.Fatalf("linked %d files, saved %d bytes: want 1 and %d", linked, saved, len(runtime))
	}
	if !sameInode(t, a, b) {
		t.Fatal("the identical files were not linked")
	}
	if sameInode(t, a, c) {
		t.Fatal("a file that differs was linked")
	}
	if sameInode(t, a, d) {
		t.Fatal("files with other names were linked")
	}
	if sameInode(t, small1, small2) {
		t.Fatal("a file under 16 KiB was linked")
	}
	got, _ := os.ReadFile(c)
	if !bytes.Equal(got, other) {
		t.Fatal("a file that was not linked changed")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*", "*.share")); len(left) != 0 {
		t.Fatalf("temporary links left: %v", left)
	}
}

func TestShareServiceFiles_IsSafeToRepeat(t *testing.T) {
	dir := t.TempDir()
	data := bytes.Repeat([]byte("x"), 40000)
	writeSvc(t, dir, "a", "lib.so", data)
	writeSvc(t, dir, "b", "lib.so", data)
	if n, _, _ := shareServiceFiles(dir); n != 1 {
		t.Fatalf("first run linked %d", n)
	}
	if n, s, _ := shareServiceFiles(dir); n != 0 || s != 0 {
		t.Fatalf("second run linked %d files (%d bytes): a link already made must be left alone", n, s)
	}
}

func TestShareServiceFiles_NothingToDoWithoutTheFolder(t *testing.T) {
	if n, _, err := shareServiceFiles(filepath.Join(t.TempDir(), "absent")); n != 0 || err != nil {
		t.Fatalf("linked %d, err %v", n, err)
	}
}

func TestCopyFile_ReplacesALinkInsteadOfWritingThroughIt(t *testing.T) {
	dir := t.TempDir()
	data := bytes.Repeat([]byte("old"), 20000)
	a := writeSvc(t, dir, "a", "lib.so", data)
	b := writeSvc(t, dir, "b", "lib.so", data)
	if n, _, _ := shareServiceFiles(dir); n != 1 || !sameInode(t, a, b) {
		t.Fatal("setup: the files should be linked")
	}
	src := filepath.Join(t.TempDir(), "lib.so")
	if err := os.WriteFile(src, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, b); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(a); !bytes.Equal(got, data) {
		t.Fatal("copying over a link wrote through it: the other service's file changed")
	}
	if got, _ := os.ReadFile(b); string(got) != "new" {
		t.Fatalf("the copy did not arrive: %q", got)
	}
}
