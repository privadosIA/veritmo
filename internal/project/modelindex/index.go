// Package modelindex keeps the content hashes of the model files installed on this machine, so that a model a picture names (by name, by its SHA-256 or by
// A1111's short AutoV2 hash) is found among them whatever the file is called (change import-every-generator, design D6).
//
// The index is filled in the background at idle priority and kept in the database: a file is hashed again only when its size or time change, so the
// 100 GB of a models folder are read once. Nothing is fetched and nothing is written outside the table.
package modelindex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Row is one indexed file: the table model_hashes.
type Row struct {
	// Path is relative to the models folder, with forward slashes.
	Path   string `gorm:"primaryKey;size:512"`
	Size   int64
	MTime  int64
	SHA256 string `gorm:"size:64;index"`
	// AutoV2 is the first 10 hex characters of the SHA-256, as A1111 shows it.
	AutoV2 string `gorm:"size:10;index"`
}

// TableName is the table of the rows.
func (Row) TableName() string { return "model_hashes" }

// Store keeps the rows between runs. A nil Store keeps them in memory only.
type Store interface {
	Load() ([]Row, error)
	Save(Row) error
	Delete(path string) error
}

// Index is the hashes of the files under a models folder.
type Index struct {
	root string
	// Safe says which files are models worth hashing (the safe formats); nil takes all regular files.
	Safe  func(name string) bool
	store Store

	mu    sync.RWMutex
	rows  map[string]Row
	ready atomic.Bool
	// scanning serialises the passes.
	scanning sync.Mutex
	lastScan atomic.Int64
	// hashed counts the files read, for the tests.
	hashed atomic.Int64
	// yield is how long the index waits between two files, so that the machine is not kept busy by it.
	yield time.Duration
}

// New is the index of a models folder.
func New(root string, store Store, safe func(string) bool) *Index {
	return &Index{root: root, store: store, Safe: safe, rows: map[string]Row{}, yield: 20 * time.Millisecond}
}

// Ready says that a whole pass has finished once: until then a search can miss files that exist.
func (x *Index) Ready() bool { return x.ready.Load() }

// Hashed is how many files have been read so far (a file that did not change is not read again).
func (x *Index) Hashed() int64 { return x.hashed.Load() }

// Refresh makes one pass: the rows of files that are gone are dropped, the new and the changed files are hashed (the others keep their row).
func (x *Index) Refresh(ctx context.Context) error {
	x.scanning.Lock()
	defer x.scanning.Unlock()
	x.lastScan.Store(time.Now().UnixNano())
	if x.store != nil && !x.ready.Load() && len(x.snapshot()) == 0 {
		if rows, err := x.store.Load(); err == nil {
			x.mu.Lock()
			for _, r := range rows {
				x.rows[r.Path] = r
			}
			x.mu.Unlock()
		}
	}
	seen := map[string]bool{}
	err := filepath.WalkDir(x.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() || (x.Safe != nil && !x.Safe(d.Name())) {
			return nil
		}
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(x.root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		x.mu.RLock()
		have, ok := x.rows[rel]
		x.mu.RUnlock()
		if ok && have.Size == fi.Size() && have.MTime == fi.ModTime().UnixNano() {
			return nil
		}
		sum, err := hashFile(ctx, p)
		if err != nil {
			return nil
		}
		x.hashed.Add(1)
		row := Row{Path: rel, Size: fi.Size(), MTime: fi.ModTime().UnixNano(), SHA256: sum, AutoV2: sum[:10]}
		x.mu.Lock()
		x.rows[rel] = row
		x.mu.Unlock()
		if x.store != nil {
			_ = x.store.Save(row)
		}
		if x.yield > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(x.yield):
			}
		}
		return nil
	})
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	x.mu.Lock()
	for path := range x.rows {
		if !seen[path] {
			delete(x.rows, path)
			if x.store != nil {
				_ = x.store.Delete(path)
			}
		}
	}
	x.mu.Unlock()
	x.ready.Store(true)
	return nil
}

func (x *Index) snapshot() []Row {
	x.mu.RLock()
	defer x.mu.RUnlock()
	out := make([]Row, 0, len(x.rows))
	for _, r := range x.rows {
		out = append(out, r)
	}
	return out
}

// Run keeps the index up to date until the context ends: a pass now and another every interval, at idle priority.
func (x *Index) Run(ctx context.Context, every time.Duration) {
	idlePriority()
	for {
		_ = x.Refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// hashFile is the SHA-256 of a file, read in pieces, stopping when the context ends.
func hashFile(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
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

// FindHash finds an installed file by a hash: the full SHA-256 or a prefix of 8 or more characters (AutoV2 is the first 10). It returns the file's name
// (without its folder, as the rest of Veritmo names models).
func (x *Index) FindHash(h string) (name string, ok bool) {
	h = strings.ToLower(strings.TrimSpace(h))
	if len(h) < 8 || len(h) > 64 {
		return "", false
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	var best Row
	for _, r := range x.rows {
		if strings.HasPrefix(r.SHA256, h) && (best.Path == "" || r.Path < best.Path) {
			best = r
		}
	}
	if best.Path == "" {
		return "", false
	}
	return filepath.Base(best.Path), true
}

// FindName finds an installed file by its name, without its extension and ignoring case: "juggernaut" finds "juggernaut.safetensors".
func (x *Index) FindName(name string) (string, bool) {
	stem := func(s string) string {
		s = strings.ToLower(filepath.Base(s))
		return strings.TrimSuffix(s, filepath.Ext(s))
	}
	want := stem(name)
	if want == "" {
		return "", false
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	var best string
	for _, r := range x.rows {
		if stem(r.Path) == want && (best == "" || r.Path < best) {
			best = r.Path
		}
	}
	if best == "" {
		return "", false
	}
	return filepath.Base(best), true
}

// Stale says that the last pass was longer ago than d: the caller can refresh before trusting a miss.
func (x *Index) Stale(d time.Duration) bool {
	return time.Since(time.Unix(0, x.lastScan.Load())) > d
}

// Locate finds a model file under root by its name, without hashing anything: the file whose base name is name, or failing that the one with the same name
// without its extension, ignoring case. It returns the path relative to root with forward slashes. It is what a name is looked up with while the index has
// not finished its first pass.
func Locate(root, name string, safe func(string) bool) (string, bool) {
	stem := func(s string) string {
		s = strings.ToLower(filepath.Base(s))
		return strings.TrimSuffix(s, filepath.Ext(s))
	}
	want, exact := stem(name), filepath.Base(name)
	var byStem string
	var found string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || found != "" {
			return nil
		}
		if d.IsDir() || (safe != nil && !safe(d.Name())) {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.Name() == exact:
			found = rel
		case byStem == "" && stem(d.Name()) == want:
			byStem = rel
		}
		return nil
	})
	if found == "" {
		found = byStem
	}
	return found, found != ""
}
