package disk

import (
	"os"
	"testing"
)

func TestFreeOfATempDir(t *testing.T) {
	dir := t.TempDir()
	free, total, err := Free(dir)
	if err != nil {
		t.Fatalf("Free(%q): %v", dir, err)
	}
	if total == 0 || free == 0 || free > total {
		t.Errorf("free %d of total %d", free, total)
	}
	if b, err := FreeBytes(dir); err != nil || b == 0 {
		t.Errorf("FreeBytes = %d, %v", b, err)
	}
}

func TestFreeOfAFile(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "x")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, _, err := Free(f.Name()); err != nil {
		t.Errorf("a file that exists has a disk: %v", err)
	}
}

func TestFreeOfNothing(t *testing.T) {
	if _, _, err := Free(t.TempDir() + "/no/such/folder"); err == nil {
		t.Error("a path that does not exist has no disk to read")
	}
}
