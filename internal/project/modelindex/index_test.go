package modelindex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type memStore struct{ rows map[string]Row }

func (m *memStore) Load() ([]Row, error) {
	var out []Row
	for _, r := range m.rows {
		out = append(out, r)
	}
	return out, nil
}
func (m *memStore) Save(r Row) error      { m.rows[r.Path] = r; return nil }
func (m *memStore) Delete(p string) error { delete(m.rows, p); return nil }

func write(t *testing.T, root, rel, body string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func safe(n string) bool {
	return strings.HasSuffix(n, ".safetensors") || strings.HasSuffix(n, ".gguf")
}

func newIndex(root string, st Store) *Index {
	x := New(root, st, safe)
	x.yield = 0
	return x
}

// A renamed model is found by its AutoV2 and by its SHA-256, and a pickle is never indexed.
func TestFindsARenamedModelByItsHashes(t *testing.T) {
	root := t.TempDir()
	write(t, root, "juggernautXL_v9.safetensors", "weights of juggernaut")
	write(t, root, "video/wan.gguf", "weights of wan")
	write(t, root, "old.ckpt", "a pickle")
	x := newIndex(root, nil)
	if err := x.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	full := sum("weights of juggernaut")
	if got, ok := x.FindHash(full[:10]); !ok || got != "juggernautXL_v9.safetensors" {
		t.Errorf("AutoV2: %q %v", got, ok)
	}
	if got, ok := x.FindHash(full); !ok || got != "juggernautXL_v9.safetensors" {
		t.Errorf("SHA-256: %q %v", got, ok)
	}
	if got, ok := x.FindHash(sum("weights of wan")[:12]); !ok || got != "wan.gguf" {
		t.Errorf("a file in a folder is named without it: %q %v", got, ok)
	}
	if _, ok := x.FindHash(sum("a pickle")[:10]); ok {
		t.Error("a pickle was indexed")
	}
	if _, ok := x.FindHash("abc"); ok {
		t.Error("a prefix shorter than 8 characters matches too much")
	}
	if got, ok := x.FindName("JUGGERNAUTXL_V9"); !ok || got != "juggernautXL_v9.safetensors" {
		t.Errorf("by name: %q %v", got, ok)
	}
}

// A file is hashed again only when its size or time change; a file that is gone leaves the index.
func TestRehashesOnlyWhatChanged(t *testing.T) {
	root := t.TempDir()
	a := write(t, root, "a.safetensors", "aaaa")
	write(t, root, "b.safetensors", "bbbb")
	st := &memStore{rows: map[string]Row{}}
	x := newIndex(root, st)
	_ = x.Refresh(context.Background())
	if x.Hashed() != 2 || len(st.rows) != 2 {
		t.Fatalf("first pass: %d hashed, %d rows kept", x.Hashed(), len(st.rows))
	}
	_ = x.Refresh(context.Background())
	if x.Hashed() != 2 {
		t.Errorf("a pass over unchanged files read %d more", x.Hashed()-2)
	}
	// change a, remove b
	if err := os.WriteFile(a, []byte("aaaa changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	_ = os.Chtimes(a, later, later)
	_ = os.Remove(filepath.Join(root, "b.safetensors"))
	_ = x.Refresh(context.Background())
	if x.Hashed() != 3 {
		t.Errorf("only the changed file is read again: %d", x.Hashed())
	}
	if _, ok := x.FindHash(sum("bbbb")[:10]); ok || len(st.rows) != 1 {
		t.Errorf("a file that is gone stays in the index: %d rows", len(st.rows))
	}
	if _, ok := x.FindHash(sum("aaaa changed")[:10]); !ok {
		t.Error("the new content is not found")
	}
}

// A new process starts from the rows in the database and reads no file again.
func TestStartsFromTheDatabase(t *testing.T) {
	root := t.TempDir()
	write(t, root, "m.safetensors", "model bytes")
	st := &memStore{rows: map[string]Row{}}
	_ = newIndex(root, st).Refresh(context.Background())
	again := newIndex(root, st)
	_ = again.Refresh(context.Background())
	if again.Hashed() != 0 {
		t.Errorf("the second process read %d files", again.Hashed())
	}
	if _, ok := again.FindHash(sum("model bytes")[:10]); !ok {
		t.Error("the rows of the database were not used")
	}
}

func TestRefreshStopsWhenTheContextEnds(t *testing.T) {
	root := t.TempDir()
	write(t, root, "m.safetensors", "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := newIndex(root, nil).Refresh(ctx); err == nil {
		t.Error("a cancelled pass reports no error")
	}
}

func TestLocateFindsAModelByNameWithoutHashing(t *testing.T) {
	root := t.TempDir()
	write(t, root, "loras/Detail.safetensors", "a")
	write(t, root, "image/base.safetensors", "b")
	write(t, root, "image/base.ckpt", "pickle")
	if rel, ok := Locate(root, "Detail.safetensors", safe); !ok || rel != "loras/Detail.safetensors" {
		t.Errorf("exact name: %q %v", rel, ok)
	}
	if rel, ok := Locate(root, "BASE", safe); !ok || rel != "image/base.safetensors" {
		t.Errorf("name without extension: %q %v", rel, ok)
	}
	if _, ok := Locate(root, "missing.safetensors", safe); ok {
		t.Error("a file that is not there was found")
	}
}
