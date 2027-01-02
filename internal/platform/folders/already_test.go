package folders

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// preCopy leaves in dst what rsync -t would: the file, with the time of the source.
func preCopy(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(src)
	if err := os.Chtimes(dst, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
}

// B4: the room asked for is what is still to be written. A copy cut near its end can be continued, and a folder that already holds the models (copied by
// hand) does not ask for the room twice; the check says how much is to copy and how much is there.
func TestAlready_TheRoomIsWhatIsStillToCopy(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	dest := filepath.Join(f.root, "nas", "models")
	for _, rel := range []string{"sd/a.safetensors", "llm/b.gguf"} {
		preCopy(t, filepath.Join(f.install, "models", filepath.FromSlash(rel)), filepath.Join(dest, filepath.FromSlash(rel)))
	}
	// the disk has room for what is missing (7 bytes) and the margin, and for nothing near the whole
	f.host.Env = func() Env {
		e, _ := testEnvAt(t, f.root, f.install)
		e.Free = func(string) (uint64, uint64, error) { return headroom + 4096, 1 << 40, nil }
		return e
	}
	f.m = NewManager(f.host)
	v, err := f.m.Check(context.Background(), CheckRequest{Role: Models, Dir: dest, Mode: Copy})
	if err != nil {
		t.Fatal(err)
	}
	if !v.OK || has(v.Problems, CodeNoRoom) {
		t.Fatalf("what is there is not asked for again: %+v", v.Problems)
	}
	if v.TotalBytes != 12007 || v.AlreadyBytes != 12000 || v.NeededBytes != 7 {
		t.Fatalf("it says how much is to copy and how much is there: total %d already %d needed %d", v.TotalBytes, v.AlreadyBytes, v.NeededBytes)
	}
	if _, err := f.change(Models, dest, Copy, CodeForeign); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("it goes on: %+v", j)
	}
	// and an empty folder does ask for all of it
	v, _ = f.m.Check(context.Background(), CheckRequest{Role: Models, Dir: filepath.Join(f.root, "other"), Mode: Copy})
	if v.OK || !has(v.Problems, CodeNoRoom) || v.AlreadyBytes != 0 {
		t.Fatalf("an empty folder needs the room of all: %+v", v)
	}
}

// the mark Veritmo leaves in a folder is not counted among what the old folder holds
func TestAlready_TheMarkIsNotCountedInTheOldFolder(t *testing.T) {
	f := newFixture(t)
	f.models(map[string]string{"a.safetensors": "aaaa"})
	a, b := filepath.Join(f.root, "a"), filepath.Join(f.root, "b")
	f.change(Models, a, Copy)
	f.restart()
	f.m.ReconcileAtStart(nil)
	f.change(Models, b, Copy, CodeOldStays)
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	if o := v.Folders[0].Old; o == nil || o.Dir != a || o.Files != 1 || o.Bytes != 4 {
		t.Fatalf("one file of 4 bytes: %+v", o)
	}
}
