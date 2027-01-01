package folders

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"veritmo/internal/platform/media"
)

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		old := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
}

func treeOf(t *testing.T, root string) *Tree {
	t.Helper()
	var tr Tree
	if err := WalkTree(osFS{}, root, func(p string) string {
		r, _ := filepath.Rel(root, p)
		if r == "." {
			return ""
		}
		return filepath.ToSlash(r)
	}, &tr); err != nil {
		t.Fatal(err)
	}
	sort.Slice(tr.Entries, func(i, j int) bool { return tr.Entries[i].Rel < tr.Entries[j].Rel })
	return &tr
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func leftovers(t *testing.T, root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, PartSuffix) {
			out = append(out, p)
		}
		return nil
	})
	return out
}

var sample1 = map[string]string{
	"a/scenes.yaml":      "scenes: [1]\n",
	"a/out/final.mp4":    strings.Repeat("v", 3<<20),
	"b/scenes.yaml":      "scenes: [2]\n",
	"b/sources/one.png":  strings.Repeat("p", 1<<20),
	"b/sources/two.png":  strings.Repeat("q", 2<<20),
	"c/cache/index.json": `{"x":1}`,
}

func TestCopier_CopiesAndVerifies(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "nuevo")
	writeTree(t, src, sample1)
	c := &Copier{Dst: dst, Tree: *treeOf(t, src), HashAll: true}
	var last Progress
	c.Progress = func(p Progress) { last = p }
	if err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for rel, body := range sample1 {
		if read(t, filepath.Join(dst, filepath.FromSlash(rel))) != body {
			t.Errorf("%s differs", rel)
		}
	}
	if len(leftovers(t, dst)) != 0 {
		t.Errorf("temporary files stayed: %v", leftovers(t, dst))
	}
	if last.FilesDone != len(sample1) || last.BytesDone != c.Tree.Bytes {
		t.Errorf("progress: %+v of %d bytes", last, c.Tree.Bytes)
	}
	if bad, err := c.Verify(context.Background()); err != nil || len(bad) != 0 {
		t.Fatalf("verify: %v %v", bad, err)
	}
	// the time is kept
	fi, _ := os.Stat(filepath.Join(dst, "a", "scenes.yaml"))
	if !sameTime(fi.ModTime(), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("modification time not kept: %v", fi.ModTime())
	}
}

// countFS counts what is opened for reading.
type countFS struct {
	osFS
	opened atomic.Int32
}

func (c *countFS) Open(p string) (io.ReadCloser, error) {
	if !strings.HasSuffix(p, ".part") {
		c.opened.Add(1)
	}
	return c.osFS.Open(p)
}

func TestCopier_CutHalfWayAndContinueDoesNotCopyAgainWhatIsDone(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "nuevo")
	writeTree(t, src, sample1)
	tree := treeOf(t, src)
	man, err := OpenManifest(filepath.Join(t.TempDir(), "m.jsonl"))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cut := context.WithCancel(context.Background())
	c := &Copier{Dst: dst, Tree: *tree, Manifest: man, HashAll: true}
	c.Progress = func(p Progress) {
		if p.FilesDone >= 3 {
			cut()
		}
	}
	if err := c.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cut: %v", err)
	}
	man.Flush()
	if len(leftovers(t, dst)) != 0 {
		t.Errorf("a cut leaves no half file: %v", leftovers(t, dst))
	}

	// the same copy again, from a new process: the manifest is read from the disk
	man2, _ := OpenManifest(man.path)
	cf := &countFS{}
	c2 := &Copier{FS: cf, Dst: dst, Tree: *tree, Manifest: man2, HashAll: true}
	if err := c2.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := int(cf.opened.Load()); got > len(tree.Entries)-3 {
		t.Errorf("only the files that were not done were read again: opened %d for %d files", got, len(tree.Entries))
	}
	if bad, err := c2.Verify(context.Background()); err != nil || len(bad) != 0 {
		t.Fatalf("verify after continuing: %v %v", bad, err)
	}
}

func TestCopier_AnEditedFileOfTheSameSizeIsCopiedAgainWhenTheCopyContinues(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "nuevo")
	writeTree(t, src, map[string]string{"p/scenes.yaml": "title: aaaa\n", "p/out/x.bin": "xx"})
	c := &Copier{Dst: dst, Tree: *treeOf(t, src), HashAll: true}
	if err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	// edited after the first pass, same size, a new time (and, worse, the same time)
	for _, newTime := range []time.Time{time.Now(), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)} {
		p := filepath.Join(src, "p", "scenes.yaml")
		body := "title: bbbb\n"
		if newTime.Year() == 2026 && read(t, p) == "title: bbbb\n" {
			body = "title: cccc\n"
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, newTime, newTime); err != nil {
			t.Fatal(err)
		}
		c2 := &Copier{Dst: dst, Tree: *treeOf(t, src), HashAll: true, Replace: false}
		// the destination is ours, found identical by content? it is not: it is the old content, so it is a conflict unless it is the copy's own
		names, err := c2.Conflicts(context.Background())
		if err != nil || len(names) != 1 || names[0] != "p/scenes.yaml" {
			t.Fatalf("an edited scenes.yaml must be seen as different even with the same size: %v %v", names, err)
		}
	}
}

func TestCopier_AFileOfOursEditedAtTheSourceIsCopiedAgainThroughTheManifest(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "nuevo")
	writeTree(t, src, map[string]string{"p/scenes.yaml": "title: aaaa\n"})
	man, _ := OpenManifest(filepath.Join(t.TempDir(), "m.jsonl"))
	c := &Copier{Dst: dst, Tree: *treeOf(t, src), HashAll: true, Manifest: man}
	if err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(src, "p", "scenes.yaml")
	_ = os.WriteFile(p, []byte("title: bbbb\n"), 0o644) // same size, new time
	// the manifest knows the destination file is ours: it may be replaced without asking
	c2 := &Copier{Dst: dst, Tree: *treeOf(t, src), HashAll: true, Manifest: man, Replace: true}
	if err := c2.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dst, "p", "scenes.yaml")) != "title: bbbb\n" {
		t.Fatal("the edited file was not copied again")
	}
	if bad, _ := c2.Verify(context.Background()); len(bad) != 0 {
		t.Fatalf("verify: %v", bad)
	}
}

// faultFS makes the disk fill after a number of bytes, or the destination go away after a number of files.
type faultFS struct {
	osFS
	fullAfter   int64
	written     int64
	vanishAfter int
	created     int
	vanish      func()
}

type limited struct {
	File
	f *faultFS
}

func (l limited) Write(b []byte) (int, error) {
	if l.f.fullAfter > 0 && l.f.written+int64(len(b)) > l.f.fullAfter {
		return 0, &os.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}
	}
	l.f.written += int64(len(b))
	return l.File.Write(b)
}

func (f *faultFS) Create(p string, m fs.FileMode) (File, error) {
	f.created++
	if f.vanishAfter > 0 && f.created > f.vanishAfter && f.vanish != nil {
		f.vanish()
		f.vanish = nil
	}
	file, err := f.osFS.Create(p, m)
	if err != nil {
		return nil, err
	}
	return limited{file, f}, nil
}

func TestCopier_TheDiskFillsUpAndNothingIsHalfWritten(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "nuevo")
	writeTree(t, src, sample1)
	c := &Copier{FS: &faultFS{fullAfter: 4 << 20}, Dst: dst, Tree: *treeOf(t, src), HashAll: true}
	if err := c.Run(context.Background()); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("a full disk: %v", err)
	}
	if len(leftovers(t, dst)) != 0 {
		t.Errorf("a full disk leaves no half file: %v", leftovers(t, dst))
	}
	for rel, body := range sample1 {
		if read(t, filepath.Join(src, filepath.FromSlash(rel))) != body {
			t.Errorf("the source must not be touched: %s", rel)
		}
	}
}

func TestCopier_TheDestinationGoesAwayHalfWay(t *testing.T) {
	src, parent := t.TempDir(), t.TempDir()
	dst := filepath.Join(parent, "nuevo")
	writeTree(t, src, sample1)
	f := &faultFS{vanishAfter: 2, vanish: func() { _ = os.RemoveAll(dst) }}
	c := &Copier{FS: f, Dst: dst, Tree: *treeOf(t, src), HashAll: true}
	err := c.Run(context.Background())
	if err == nil || (!errors.Is(err, ErrLost) && !errors.Is(err, fs.ErrNotExist)) {
		t.Fatalf("a destination that vanishes must stop the copy: %v", err)
	}
	// and so does the unmounted network folder: an empty folder without its mark
	dst2 := filepath.Join(parent, "nas")
	_ = os.MkdirAll(dst2, 0o755)
	_ = os.WriteFile(filepath.Join(dst2, media.Marker), []byte("x"), 0o644)
	f2 := &faultFS{vanishAfter: 2, vanish: func() { _ = os.Remove(filepath.Join(dst2, media.Marker)) }}
	c2 := &Copier{FS: f2, Dst: dst2, Tree: *treeOf(t, src), HashAll: true, ExpectMark: true}
	if err := c2.Run(context.Background()); !errors.Is(err, ErrLost) {
		t.Fatalf("a folder that lost its mark: %v", err)
	}
}

func TestCopier_NothingIsOverwrittenWithoutSayingSo(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	writeTree(t, src, map[string]string{"x/a.yaml": "new", "x/b.yaml": "same"})
	writeTree(t, dst, map[string]string{"x/a.yaml": "OLD-longer", "x/b.yaml": "same", "x/mine.txt": "keep"})
	c := &Copier{Dst: dst, Tree: *treeOf(t, src), HashAll: true}
	if err := c.Run(context.Background()); !errors.Is(err, ErrConflict) || len(c.ConflictNames()) != 1 || c.ConflictNames()[0] != "x/a.yaml" {
		t.Fatalf("one file in conflict: %v %v", err, c.ConflictNames())
	}
	if read(t, filepath.Join(dst, "x", "a.yaml")) != "OLD-longer" {
		t.Fatal("nothing may be overwritten")
	}
	c.Replace = true
	if err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dst, "x", "a.yaml")) != "new" || read(t, filepath.Join(dst, "x", "a.yaml"+ReplacedSuffix)) != "OLD-longer" || read(t, filepath.Join(dst, "x", "mine.txt")) != "keep" {
		t.Fatal("the file that was there is kept beside, and the others are not touched")
	}
}

func TestCopier_VerifyFindsWhatIsMissingOrDifferent(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "n")
	writeTree(t, src, sample1)
	c := &Copier{Dst: dst, Tree: *treeOf(t, src), HashAll: true}
	if err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dst, "b", "sources", "one.png"))
	b[10] ^= 0xff // same size, other content
	_ = os.WriteFile(filepath.Join(dst, "b", "sources", "one.png"), b, 0o644)
	_ = os.Remove(filepath.Join(dst, "c", "cache", "index.json"))
	bad, err := c.Verify(context.Background())
	if err != nil || len(bad) != 2 {
		t.Fatalf("two files are wrong: %v %v", bad, err)
	}
	reasons := map[string]string{}
	for _, m := range bad {
		reasons[m.Rel] = m.Reason
	}
	if reasons["b/sources/one.png"] != "content differs" || reasons["c/cache/index.json"] != "missing" {
		t.Errorf("reasons: %v", reasons)
	}
}

func TestCopier_ModelsAreCheckedBySizeAndTimeAndByDigestWhereTheCatalogGivesOne(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "n")
	writeTree(t, src, map[string]string{"a.safetensors": strings.Repeat("a", 1000), "b.gguf": strings.Repeat("b", 1000)})
	tree := treeOf(t, src)
	sum := func(s string) string {
		h, _ := hashFile(context.Background(), osFS{}, filepath.Join(src, s))
		return h
	}
	for i := range tree.Entries {
		if tree.Entries[i].Rel == "a.safetensors" {
			tree.Entries[i].SHA256 = sum("a.safetensors") // the catalog knows this one
		}
	}
	c := &Copier{Dst: dst, Tree: *tree} // HashAll false: models
	if err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(filepath.Join(dst, "a.safetensors"))
	a[5] ^= 1
	_ = os.WriteFile(filepath.Join(dst, "a.safetensors"), a, 0o644)
	_ = os.Chtimes(filepath.Join(dst, "a.safetensors"), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	b, _ := os.ReadFile(filepath.Join(dst, "b.gguf"))
	b[5] ^= 1
	_ = os.WriteFile(filepath.Join(dst, "b.gguf"), b, 0o644)
	_ = os.Chtimes(filepath.Join(dst, "b.gguf"), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	bad, _ := c.Verify(context.Background())
	if len(bad) != 1 || bad[0].Rel != "a.safetensors" {
		t.Fatalf("the digest of the catalog finds the damaged model; the one without a digest is checked by size and time only: %v", bad)
	}
}

// editFS changes a file of the source while it is being read.
type editFS struct {
	osFS
	path string
	done atomic.Bool
}

type editReader struct {
	io.ReadCloser
	f    *editFS
	read int
}

func (e *editFS) Open(p string) (io.ReadCloser, error) {
	r, err := e.osFS.Open(p)
	if err != nil || p != e.path {
		return r, err
	}
	return &editReader{ReadCloser: r, f: e}, nil
}

func (r *editReader) Read(b []byte) (int, error) {
	n, err := r.ReadCloser.Read(b)
	r.read += n
	if r.read > 1<<20 && r.f.done.CompareAndSwap(false, true) {
		_ = os.WriteFile(r.f.path, []byte(strings.Repeat("b", 3<<20)), 0o644)
		later := time.Now().Add(time.Hour)
		_ = os.Chtimes(r.f.path, later, later)
	}
	return n, err
}

func TestCopier_AFileThatChangesWhileItIsCopiedIsCopiedAgain(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "n")
	writeTree(t, src, map[string]string{"p/scenes.yaml": strings.Repeat("a", 3<<20)})
	c := &Copier{FS: &editFS{path: filepath.Join(src, "p", "scenes.yaml")}, Dst: dst, Tree: *treeOf(t, src), HashAll: true}
	if err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dst, "p", "scenes.yaml")) != strings.Repeat("b", 3<<20) {
		t.Fatal("the copy kept the content that the file had before it changed")
	}
}
