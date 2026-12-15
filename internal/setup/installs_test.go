package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKnownInstallsListsEveryFolderWithARecordAndDropsTheRest(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, d := range []string{a, b} {
		rec := Record{Version: 1, Items: map[string]RecordedItem{}}
		if err := rec.save(d); err != nil {
			t.Fatal(err)
		}
	}
	if got := KnownInstalls(); len(got) < 2 {
		t.Fatalf("both installs should be known, got %v", got)
	}
	os.Remove(filepath.Join(b, RecordFile)) // removed: it leaves the list
	for _, d := range KnownInstalls() {
		if d == cleanDir(b) {
			t.Fatalf("a folder without a record is still listed: %v", d)
		}
	}
	found := false
	for _, d := range KnownInstalls() {
		found = found || d == cleanDir(a)
	}
	if !found {
		t.Fatal("the folder with a record disappeared")
	}
}
