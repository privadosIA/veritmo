package folders

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// flip changes a byte of a file and puts its size and its time back: what a size-and-time check cannot see.
func flip(t *testing.T, p string) {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	b[len(b)/2] ^= 0xff
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
}

// A3: a model the catalog has no digest for (a LoRA of the person's own) cannot be downloaded again: before the old one is deleted the content of the copy is
// compared with what was copied.
func TestContent_AModelWithoutADigestIsComparedByContentBeforeItIsDeleted(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	dest := filepath.Join(f.root, "nas", "models")
	f.change(Models, dest, Copy)
	f.restart()
	f.m.ReconcileAtStart(nil)
	// the copy is damaged without a change of size or of time
	flip(t, filepath.Join(dest, "llm", "b.gguf"))
	v, _ := f.m.View(context.Background())
	out, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: v.Folders[0].Old.Dir})
	if err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(v.Folders[0].Old.Dir, "llm", "b.gguf")) != modelFiles["llm/b.gguf"] {
		t.Fatal("the only good file was deleted")
	}
	if !strings.Contains(strings.Join(out.Left, " "), "llm/b.gguf") || out.Files != 2 {
		t.Fatalf("the damaged one is kept and named, the good ones go: %+v", out)
	}
}

// the same for a folder filled by hand (there is no manifest of what was copied): both files are read and compared
func TestContent_ACopyMadeByHandIsComparedToo(t *testing.T) {
	f := newFixture(t)
	f.models(map[string]string{"a.safetensors": strings.Repeat("a", 4000), "b.safetensors": strings.Repeat("b", 4000)})
	dest := filepath.Join(f.root, "nas", "models")
	for _, n := range []string{"a.safetensors", "b.safetensors"} {
		preCopy(t, filepath.Join(f.install, "models", n), filepath.Join(dest, n))
	}
	flip(t, filepath.Join(dest, "b.safetensors"))
	f.change(Models, dest, Copy, CodeForeign)
	// the copy trusts size and time for models; the deletion does not
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	out, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: v.Folders[0].Old.Dir})
	if err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(v.Folders[0].Old.Dir, "b.safetensors")) != strings.Repeat("b", 4000) {
		t.Fatal("the only good file was deleted")
	}
	if out.Files != 1 {
		t.Fatalf("only the one that is equal goes: %+v", out)
	}
}

// slowReads holds the reading of files, after the first few, until it is released, so that a test can look at the progress.
type slowReads struct {
	osFS
	reads atomic.Int32
	gate  chan struct{}
}

type heldReader struct {
	io.ReadCloser
	s *slowReads
}

func (h heldReader) Read(b []byte) (int, error) {
	if h.s.reads.Add(1) > 3 {
		<-h.s.gate
	}
	return h.ReadCloser.Read(b)
}

func (s *slowReads) Open(p string) (io.ReadCloser, error) {
	rc, err := s.osFS.Open(p)
	if err != nil {
		return nil, err
	}
	return heldReader{rc, s}, nil
}

// A3: the progress is seen while it takes long.
func TestContent_TheProgressOfTheDeletionIsSeenWhileItReads(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	dest := filepath.Join(f.root, "nas", "models")
	f.change(Models, dest, Copy)
	f.restart()
	f.m.ReconcileAtStart(nil)
	slow := &slowReads{gate: make(chan struct{})}
	f.host.FS = slow
	f.m = NewManager(f.host)
	f.m.Applied(f.host.Resolved)
	v, _ := f.m.View(context.Background())
	old := v.Folders[0].Old.Dir
	done := make(chan error, 1)
	go func() {
		_, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: old})
		done <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	var seen *Removal
	for time.Now().Before(deadline) {
		v, _ = f.m.View(context.Background())
		if o := v.Folders[0].Old; o != nil && o.Removal != nil && o.Removal.FilesTotal > 0 {
			seen = o.Removal
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(slow.gate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if seen == nil || seen.Phase != "checking" || seen.FilesTotal != 3 || seen.Current == "" {
		t.Fatalf("the progress while it reads: %+v", seen)
	}
}
