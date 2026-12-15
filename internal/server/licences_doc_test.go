package server

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Every entry of the catalog has its row in docs/MODEL_LICENCES.md, so a model cannot be added without its licence
// being read and written down (change h3-licence-territory, 3.2).
func TestEveryCatalogEntryHasARowInTheLicencesPage(t *testing.T) {
	page, err := os.ReadFile("../../docs/MODEL_LICENCES.md")
	if err != nil {
		t.Fatal(err)
	}
	// Only catalog.json: the private edition's own entries are not described in the public docs.
	var public []catalogEntry
	if err := json.Unmarshal(catalogJSON, &public); err != nil {
		t.Fatal(err)
	}
	for _, e := range public {
		if !strings.Contains(string(page), "`"+e.ID+"`") {
			t.Errorf("docs/MODEL_LICENCES.md has no row for the catalog entry %q", e.ID)
		}
	}
}
