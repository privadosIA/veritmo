package folders

// copy.go: the copy of what a folder holds to another (spec folder-choice, "A folder can be changed by using what is there or by copying what is kept").
// Each file is written under a temporary name and renamed when it is whole, so a cut leaves no half file under its real name; what is already there and
// identical is not copied again; nothing that is there with other content is overwritten unless it was accepted; and every file is checked at the end.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"veritmo/internal/platform/media"
)

// PartSuffix is what a file being copied is called until it is whole.
const PartSuffix = ".veritmo-part"

// ReplacedSuffix is what a file of the destination that was accepted to be replaced is called afterwards.
const ReplacedSuffix = ".replaced-by-veritmo"

// Entry is a file to copy: where it is, where it goes (relative to the destination) and what it is now.
type Entry struct {
	Rel   string      `json:"rel"`
	Src   string      `json:"src"`
	Size  int64       `json:"size"`
	MTime time.Time   `json:"mtime"`
	Mode  fs.FileMode `json:"mode"`
	// SHA256 is what the catalog says the file must be (models); "" when it does not say.
	SHA256 string `json:"sha256,omitempty"`
}

// Tree is what a copy is going to copy.
type Tree struct {
	Entries []Entry
	// Dirs are the folders to make even if nothing is in them.
	Dirs []string
	// Skipped are the links that lead nowhere: they are not copied, and a copy says so (CodeNotCopied). Unreadable are the files and folders that cannot be
	// read: a copy of them cannot be made, and it fails (CodeUnreadable).
	Skipped    []string
	Unreadable []string
	// Links are the links to folders of outside the folders the copy takes things out of: they are made again at the destination. A link that leads into
	// them has its content copied as a folder.
	Links []Link
	Bytes int64

	guard   []string
	visited map[string]bool
}

// Link is a link to a folder that is made again at the destination, pointing where it pointed.
type Link struct {
	Rel    string `json:"rel"`
	Target string `json:"target"`
}

// WalkTree lists the files under src, giving each the relative name rel(path). A link to a file is a file (its content is copied). A link to a folder that
// leads into the folders the tree takes things out of is a folder (its content is copied); one that leads outside is made again at the destination. A link
// that leads nowhere is said, and what cannot be read is listed apart.
func WalkTree(fsys FS, src string, rel func(p string) string, t *Tree) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && p != src {
				return nil // gone while it was being read
			}
			if p != src && (errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EACCES)) {
				if r := rel(p); r != "" {
					t.Unreadable = append(t.Unreadable, r)
				}
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			return err
		}
		r := rel(p)
		if r == "" {
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, PartSuffix) || name == media.Marker || strings.Contains(name, ReplacedSuffix) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			t.Dirs = append(t.Dirs, r)
			return nil
		}
		fi, err := fsys.Stat(p) // follows a link
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				t.Skipped = append(t.Skipped, r) // a link that leads nowhere
			} else {
				t.Unreadable = append(t.Unreadable, r)
			}
			return nil
		}
		if fi.IsDir() {
			return t.followLink(fsys, p, r)
		}
		if !fi.Mode().IsRegular() {
			return nil
		}
		if rc, err := fsys.Open(p); err != nil {
			t.Unreadable = append(t.Unreadable, r)
			return nil
		} else {
			_ = rc.Close()
		}
		t.Entries = append(t.Entries, Entry{Rel: r, Src: p, Size: fi.Size(), MTime: fi.ModTime(), Mode: fi.Mode().Perm()})
		t.Bytes += fi.Size()
		return nil
	})
}

// followLink handles a link to a folder found at p, called r in the tree.
func (t *Tree) followLink(fsys FS, p, r string) error {
	real := realPath(p)
	if !leadsInto(t.guard, p) {
		t.Links = append(t.Links, Link{Rel: r, Target: real})
		return nil
	}
	if t.visited == nil {
		t.visited = map[string]bool{}
	}
	if t.visited[real] {
		t.Skipped = append(t.Skipped, r) // a link that goes round
		return nil
	}
	t.visited[real] = true
	t.Dirs = append(t.Dirs, r)
	return WalkTree(fsys, real, func(q string) string {
		sub, err := filepath.Rel(real, q)
		if err != nil {
			return ""
		}
		if sub = filepath.ToSlash(sub); sub == "." {
			return r
		}
		return r + "/" + sub
	}, t)
}

// Progress is what the copy tells while it runs.
type Progress struct {
	FilesTotal, FilesDone int
	BytesTotal, BytesDone int64
	Current               string
	Rate                  int64 // bytes per second, over the last seconds
	Phase                 string
}

// done is what the manifest says about a file the copy wrote.
type done struct {
	Rel      string    `json:"rel"`
	Size     int64     `json:"size"`
	MTime    time.Time `json:"mtime"`
	SHA256   string    `json:"sha256"`
	SrcSize  int64     `json:"src_size"`
	SrcMTime time.Time `json:"src_mtime"`
}

// Manifest remembers which files of the destination the copy wrote, so that going on after a cut does not read them again. It is only a shortcut:
// a file it does not know is looked at and compared, never trusted.
type Manifest struct {
	mu   sync.Mutex
	path string
	by   map[string]done
	w    *bufio.Writer
	f    *os.File
}

// OpenManifest reads the manifest at path (it may not be there) and opens it to add to.
func OpenManifest(path string) (*Manifest, error) {
	m := &Manifest{path: path, by: map[string]done{}}
	if b, err := os.ReadFile(path); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			var d done
			if line != "" && json.Unmarshal([]byte(line), &d) == nil {
				m.by[d.Rel] = d
			}
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	m.f, m.w = f, bufio.NewWriter(f)
	return m, nil
}

func (m *Manifest) get(rel string) (done, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.by[rel]
	return d, ok
}

// forget drops what the manifest says about a file: it is looked at again.
func (m *Manifest) forget(rel string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.by, rel)
}

// Forget drops the files named from the manifest, so that the next pass looks at them again.
func (m *Manifest) Forget(rels ...string) {
	for _, r := range rels {
		m.forget(r)
	}
}

func (m *Manifest) put(d done) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.by[d.Rel] = d
	b, _ := json.Marshal(d)
	_, _ = m.w.Write(append(b, '\n'))
}

// Flush writes what is held; Close flushes and closes.
func (m *Manifest) Flush() {
	m.mu.Lock()
	defer m.mu.Unlock()
	_ = m.w.Flush()
	_ = m.f.Sync()
}

// Close closes the file.
func (m *Manifest) Close() error {
	m.Flush()
	return m.f.Close()
}

// Remove deletes the file of the manifest.
func (m *Manifest) Remove() { _ = os.Remove(m.path) }

// Copier copies a tree to a folder.
type Copier struct {
	FS FS
	// Dst is the folder the files go to; Tree what to copy.
	Dst  string
	Tree Tree
	// Manifest is optional.
	Manifest *Manifest
	// Replace says that a file of the destination with another content is kept aside (<name>.replaced-by-veritmo) and replaced. Without it that is a
	// conflict and nothing is copied.
	Replace bool
	// HashAll compares the content of files of the same size even when their time is the same (the projects: a scenes.yaml that was edited weighs the same).
	HashAll bool
	// Progress is called at most every 200 ms and at the end of each file.
	Progress func(Progress)

	mu       sync.Mutex
	prog     Progress
	last     time.Time
	window   []sample
	conflict []string
	// Guard are the folders the copy takes things out of: a file or folder of the destination that leads to one of them is not a copy.
	Guard []string
	// ExpectMark says that the destination carries the mark of the media package: a copy that finds it gone stops (a network folder that was unmounted).
	ExpectMark bool
}

type sample struct {
	at    time.Time
	bytes int64
}

func (c *Copier) fs() FS {
	if c.FS == nil {
		return osFS{}
	}
	return c.FS
}

func (c *Copier) report(force bool, p func(*Progress)) {
	c.mu.Lock()
	p(&c.prog)
	now := time.Now()
	c.window = append(c.window, sample{now, c.prog.BytesDone})
	for len(c.window) > 1 && now.Sub(c.window[0].at) > 4*time.Second {
		c.window = c.window[1:]
	}
	if len(c.window) > 1 {
		a, b := c.window[0], c.window[len(c.window)-1]
		if dt := b.at.Sub(a.at).Seconds(); dt > 0 {
			c.prog.Rate = int64(float64(b.bytes-a.bytes) / dt)
		}
	}
	out := c.prog
	fire := force || now.Sub(c.last) >= 200*time.Millisecond
	if fire {
		c.last = now
	}
	c.mu.Unlock()
	if fire && c.Progress != nil {
		c.Progress(out)
	}
}

// Conflicts looks, without writing anything, for the files of the destination that have the name of one to copy and another content, and returns their
// names. A file is the same when its size is and, for the ones that must be compared, its content is.
func (c *Copier) Conflicts(ctx context.Context) ([]string, error) {
	var out []string
	for _, e := range c.Tree.Entries {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		dst := filepath.Join(c.Dst, filepath.FromSlash(e.Rel))
		if c.leads(dst, e) {
			continue // a link to the old file: it is replaced by the copy, not a conflict
		}
		fi, err := c.fs().Stat(dst)
		if err != nil || fi.IsDir() {
			continue
		}
		if _, ours := c.ours(e.Rel, fi); ours {
			continue // what this copy wrote: it is replaced, not a conflict
		}
		same, err := c.same(ctx, e, dst, fi)
		if err != nil {
			return out, err
		}
		if !same {
			out = append(out, e.Rel)
		}
	}
	out = append(out, c.LinkConflicts()...)
	sort.Strings(out)
	return out, nil
}

// ours says whether the file at the destination is exactly what this copy wrote (the manifest knows its size and its time).
func (c *Copier) ours(rel string, fi fs.FileInfo) (done, bool) {
	d, ok := c.manifestKnows(rel)
	if !ok || fi.Size() != d.Size || !sameTime(fi.ModTime(), d.MTime) {
		return done{}, false
	}
	return d, true
}

// same says whether the file at dst is the file e: the same size, and the same time (models) or the same content (when it has to be compared, or when
// the time is not the same).
func (c *Copier) same(ctx context.Context, e Entry, dst string, fi fs.FileInfo) (bool, error) {
	if c.leads(dst, e) {
		return false, nil
	}
	if fi.Size() != e.Size {
		return false, nil
	}
	if !c.HashAll && sameTime(fi.ModTime(), e.MTime) {
		return true, nil
	}
	a, err := hashFile(ctx, c.fs(), e.Src)
	if err != nil {
		return false, err
	}
	b, err := hashFile(ctx, c.fs(), dst)
	if err != nil {
		return false, err
	}
	return a == b, nil
}

// sameTime compares two modification times with the precision a FAT or exFAT disk keeps (two seconds).
func sameTime(a, b time.Time) bool {
	d := a.Sub(b)
	if d < 0 {
		d = -d
	}
	return d <= 2*time.Second
}

func hashFile(ctx context.Context, fsys FS, p string) (string, error) {
	f, err := fsys.Open(p)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Error codes of a copy that failed.
var (
	ErrNoRoom      = errors.New("the destination ran out of room")
	ErrLost        = errors.New("the destination is not there any more (a disk that was unmounted?)")
	ErrConflict    = errors.New("files of the destination have other content")
	ErrSourceMoved = errors.New("a file changed while it was being copied")
)

// Run copies. It returns when everything is copied, when ctx is cancelled (what is whole stays) or at the first failure. With files in conflict and no
// Replace it copies nothing and returns ErrConflict (Conflicts says which).
func (c *Copier) Run(ctx context.Context) error {
	fsys := c.fs()
	if err := fsys.MkdirAll(c.Dst, 0o755); err != nil {
		return fmt.Errorf("%s: %w", c.Dst, err)
	}
	if !c.Replace {
		names, err := c.Conflicts(ctx)
		if err != nil {
			return err
		}
		if len(names) > 0 {
			c.conflict = names
			return ErrConflict
		}
	}
	c.report(true, func(p *Progress) {
		p.FilesTotal, p.BytesTotal, p.FilesDone, p.BytesDone, p.Phase = len(c.Tree.Entries), c.Tree.Bytes, 0, 0, "copying"
	})
	for _, d := range c.Tree.Dirs {
		if err := fsys.MkdirAll(filepath.Join(c.Dst, filepath.FromSlash(d)), 0o755); err != nil {
			return c.lost(err)
		}
	}
	if err := c.links(); err != nil {
		return err
	}
	for _, e := range c.Tree.Entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := c.stillThere(); err != nil {
			return err
		}
		if err := c.one(ctx, e); err != nil {
			return err
		}
		c.report(true, func(p *Progress) { p.FilesDone++ })
	}
	return nil
}

// links makes again at the destination the links to folders of outside the old one. One that is there already and goes where it should stays; a link
// there that leads into the old folder is replaced; anything else with that name is a conflict, kept aside when it was accepted.
func (c *Copier) links() error {
	for _, l := range c.Tree.Links {
		dst := filepath.Join(c.Dst, filepath.FromSlash(l.Rel))
		switch c.linkState(l) {
		case linkInPlace:
			continue // the folder it leads to is the one at dst already (or dst is a link that goes there): nothing to make, nothing to move
		case linkToReplace:
			if err := c.fs().Remove(dst); err != nil { // a link of the old folder that was left in the new one: only a name
				return err
			}
		case linkConflict:
			if !c.Replace {
				c.conflict = append(c.conflict, l.Rel)
				return ErrConflict
			}
			if err := c.fs().Rename(dst, dst+ReplacedSuffix); err != nil {
				return err
			}
		}
		if err := c.fs().MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return c.lost(err)
		}
		if err := os.Symlink(l.Target, dst); err != nil {
			return fmt.Errorf("the link %s: %w", l.Rel, err)
		}
	}
	return nil
}

type linkKind int

const (
	linkFree      linkKind = iota // nothing there: the link is made
	linkInPlace                   // what is there is the folder the link leads to, or a link that leads to it
	linkToReplace                 // a link there that leads into the folders the copy takes things out of, or anywhere else of the old folder's
	linkConflict                  // a real file or folder, or a link to somewhere else
)

// linkState says what is at the place of a link of the old folder in the new one. A real folder that is the very folder the link leads to is in its place:
// making a link there would make it lead to itself.
func (c *Copier) linkState(l Link) linkKind {
	dst := filepath.Join(c.Dst, filepath.FromSlash(l.Rel))
	fi, err := os.Lstat(dst)
	if err != nil {
		return linkFree
	}
	if realPath(dst) == realPath(l.Target) {
		return linkInPlace
	}
	if fi.Mode()&os.ModeSymlink != 0 && leadsInto(c.Guard, dst) {
		return linkToReplace
	}
	return linkConflict
}

// LinkConflicts are the links of the old folder that have a real folder or file, or a link to somewhere else, at their place in the destination.
func (c *Copier) LinkConflicts() []string {
	var out []string
	for _, l := range c.Tree.Links {
		if c.linkState(l) == linkConflict {
			out = append(out, l.Rel)
		}
	}
	return out
}

// ConflictNames are the files that stopped the copy.
func (c *Copier) ConflictNames() []string { return c.conflict }

// stillThere notices a destination that went away: its folder, or the mark that the disk it was on leaves (an unmounted network folder is an empty
// folder at its mount point).
func (c *Copier) stillThere() error {
	if _, err := c.fs().Stat(c.Dst); err != nil {
		return c.lost(err)
	}
	if _, err := c.fs().Stat(filepath.Join(c.Dst, media.Marker)); err != nil && c.ExpectMark {
		return ErrLost
	}
	return nil
}

func (c *Copier) lost(err error) error {
	if errors.Is(err, syscall.ENOSPC) {
		return ErrNoRoom
	}
	if errors.Is(err, fs.ErrNotExist) {
		return ErrLost
	}
	return err
}

func (c *Copier) one(ctx context.Context, e Entry) error {
	fsys := c.fs()
	dst := filepath.Join(c.Dst, filepath.FromSlash(e.Rel))
	c.report(false, func(p *Progress) { p.Current = e.Rel })
	if err := c.unlinkLeads(dst, e); err != nil {
		return err
	}

	if fi, err := fsys.Stat(dst); err == nil && !fi.IsDir() {
		if d, ours := c.ours(e.Rel, fi); ours {
			if d.SrcSize == e.Size && sameTime(d.SrcMTime, e.MTime) {
				// this copy wrote it and neither side has changed since
				c.report(false, func(p *Progress) { p.BytesDone += e.Size })
				return nil
			}
			// this copy wrote it and the source was edited after: it is written again, there is nothing of anybody else's to keep
			if err := fsys.Remove(dst); err != nil {
				return err
			}
		} else {
			same, err := c.same(ctx, e, dst, fi)
			if err != nil {
				return err
			}
			if same {
				c.report(false, func(p *Progress) { p.BytesDone += e.Size })
				return nil
			}
			if !c.Replace {
				return ErrConflict
			}
			// the file that was there is kept, not destroyed
			aside := dst + ReplacedSuffix
			for i := 2; ; i++ {
				if _, err := fsys.Stat(aside); err != nil {
					break
				}
				aside = fmt.Sprintf("%s%s.%d", dst, ReplacedSuffix, i)
			}
			if err := fsys.Rename(dst, aside); err != nil {
				return err
			}
		}
	}
	if err := fsys.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return c.lost(err)
	}
	for attempt := 0; attempt < 3; attempt++ {
		sha, err := c.write(ctx, e, dst)
		if err != nil {
			return err
		}
		// a file that changed while it was read is read again
		if fi, err := fsys.Stat(e.Src); err == nil && (fi.Size() != e.Size || !sameTime(fi.ModTime(), e.MTime)) {
			e.Size, e.MTime = fi.Size(), fi.ModTime()
			_ = fsys.Remove(dst)
			continue
		}
		if c.Manifest != nil {
			c.Manifest.put(done{Rel: e.Rel, Size: e.Size, MTime: e.MTime, SHA256: sha, SrcSize: e.Size, SrcMTime: e.MTime})
		}
		return nil
	}
	return fmt.Errorf("%s: %w", e.Rel, ErrSourceMoved)
}

func (c *Copier) manifestKnows(rel string) (done, bool) {
	if c.Manifest == nil {
		return done{}, false
	}
	return c.Manifest.get(rel)
}

// write copies the file under a temporary name, hashing what it reads, and renames it when it is whole.
func (c *Copier) write(ctx context.Context, e Entry, dst string) (string, error) {
	fsys := c.fs()
	in, err := fsys.Open(e.Src)
	if err != nil {
		return "", fmt.Errorf("%s: %w", e.Src, err)
	}
	defer func() { _ = in.Close() }()
	part := dst + PartSuffix
	mode := e.Mode
	if mode == 0 {
		mode = 0o644
	}
	out, err := fsys.Create(part, mode)
	if err != nil {
		return "", c.lost(err)
	}
	h := sha256.New()
	buf := make([]byte, 1<<20)
	fail := func(err error) (string, error) {
		_ = out.Close()
		_ = fsys.Remove(part)
		if errors.Is(err, context.Canceled) {
			return "", err
		}
		return "", c.lost(err)
	}
	for {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			if _, werr := out.Write(buf[:n]); werr != nil {
				return fail(werr)
			}
			c.report(false, func(p *Progress) { p.BytesDone += int64(n) })
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return fail(fmt.Errorf("%s: %w", e.Src, rerr))
		}
	}
	if err := out.Sync(); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		_ = fsys.Remove(part)
		return "", c.lost(err)
	}
	if err := fsys.Chtimes(part, e.MTime); err != nil {
		_ = fsys.Remove(part)
		return "", err
	}
	if err := fsys.Rename(part, dst); err != nil {
		_ = fsys.Remove(part)
		return "", c.lost(err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Mismatch is a file that is not what it should be after the copy.
type Mismatch struct {
	Rel    string
	Reason string
}

// Verify checks every file of the tree in the destination: it is there, with the size and the time of its source, and with its SHA-256 when it has to
// be compared (every file of the projects: HashAll; the files of the models that the catalog gives a digest for). It stops at the first cancel.
func (c *Copier) Verify(ctx context.Context) ([]Mismatch, error) {
	var bad []Mismatch
	fsys := c.fs()
	c.report(true, func(p *Progress) { p.Phase, p.FilesDone, p.BytesDone = "verifying", 0, 0 })
	for _, l := range c.Tree.Links {
		dst := filepath.Join(c.Dst, filepath.FromSlash(l.Rel))
		if _, err := os.Lstat(dst); err != nil || realPath(dst) != realPath(l.Target) {
			bad = append(bad, Mismatch{l.Rel, "the link is not there or goes elsewhere"})
		}
	}
	for _, e := range c.Tree.Entries {
		if err := ctx.Err(); err != nil {
			return bad, err
		}
		c.report(false, func(p *Progress) { p.Current = e.Rel })
		dst := filepath.Join(c.Dst, filepath.FromSlash(e.Rel))
		fi, err := fsys.Stat(dst)
		switch {
		case err != nil:
			bad = append(bad, Mismatch{e.Rel, "missing"})
		case c.leads(dst, e):
			bad = append(bad, Mismatch{e.Rel, "leads to the old folder: it is not a copy"})
		case fi.Size() != e.Size:
			bad = append(bad, Mismatch{e.Rel, fmt.Sprintf("size %d, expected %d", fi.Size(), e.Size)})
		default:
			if !c.HashAll && e.SHA256 == "" {
				if !sameTime(fi.ModTime(), e.MTime) {
					bad = append(bad, Mismatch{e.Rel, "time differs"})
				}
				break
			}
			want := e.SHA256
			if want == "" {
				// the file now at the source: it is what was copied, or it changed after the copy
				w, herr := hashFile(ctx, fsys, e.Src)
				if herr != nil {
					return bad, herr
				}
				want = w
			}
			got, herr := hashFile(ctx, fsys, dst)
			if herr != nil {
				return bad, herr
			}
			if got != want {
				bad = append(bad, Mismatch{e.Rel, "content differs"})
			}
		}
		c.report(false, func(p *Progress) { p.FilesDone++; p.BytesDone += e.Size })
	}
	c.report(true, func(p *Progress) {})
	return bad, nil
}

// alreadyThere is how many bytes of the tree are in the destination already, equal to their source: the same size and the same time, which is what a
// copy leaves (it sets the time of each file), and what a copy made by hand with rsync leaves too. What leads to the old folder is not there.
func (c *Copier) alreadyThere(t Tree) int64 {
	var n int64
	for _, e := range t.Entries {
		dst := filepath.Join(c.Dst, filepath.FromSlash(e.Rel))
		if c.leads(dst, e) {
			continue
		}
		if fi, err := c.fs().Stat(dst); err == nil && !fi.IsDir() && fi.Size() == e.Size && sameTime(fi.ModTime(), e.MTime) {
			n += e.Size
		}
	}
	return n
}
