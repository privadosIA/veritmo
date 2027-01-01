package models

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A file with the name of the catalog's is not the model when its size is not the one the catalog gives (a copy cut half-way, a file that is another
// one): the panel does not offer it as installed and says it is incomplete. Nothing is read: only the size of the entry.
func TestCatalogInstalled_AFileOfAnotherSizeIsNotTheModel(t *testing.T) {
	s := newAssetServer(t)
	e := catalogEntryByID(t, "lora-lcm-sd15")
	k, ok := FindKind(e.Kind)
	if !ok || len(e.Files) != 1 || e.SizeBytes <= 0 {
		t.Fatalf("the fixture: %+v", e)
	}
	dir := s.KindDir(k)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, e.Files[0].Name)
	put := func(size int64) {
		f, err := os.Create(p) // sparse: the size is what counts, nothing is written
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	read := func() catalogEntry {
		rec := call(s.Handler(), "GET", "/api/assets/catalog", "")
		var out struct{ Entries []catalogEntry }
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		for _, x := range out.Entries {
			if x.ID == e.ID {
				return x
			}
		}
		t.Fatal("not listed")
		return catalogEntry{}
	}
	put(e.SizeBytes)
	if x := read(); !x.Installed || x.Incomplete {
		t.Errorf("the file has the catalog's size: %+v", x)
	}
	put(e.SizeBytes / 2)
	if x := read(); x.Installed || !x.Incomplete || len(x.MissingFiles) != 1 || x.MissingFiles[0] != e.Files[0].Name {
		t.Errorf("a file of another size is incomplete, not installed: %+v", x)
	}
	put(0)
	if x := read(); x.Installed || !x.Incomplete {
		t.Errorf("an empty file is not the model: %+v", x)
	}
	_ = os.Remove(p)
	if x := read(); x.Installed || x.Incomplete {
		t.Errorf("nothing there is simply not installed: %+v", x)
	}
}
