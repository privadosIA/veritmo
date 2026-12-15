package server

import "testing"

// The setup page adds up what a selection takes on disk from size_bytes of the catalog (add-setup-wizard D4): an entry without one would
// count as nothing and the total would be short. A new entry says its size, from the sizes of its files on Hugging Face or measured once.
func TestEveryCatalogEntryHasASizeForTheSetupPage(t *testing.T) {
	for _, e := range Catalog() {
		if e.SizeBytes <= 0 {
			t.Errorf("catalog entry %q has no size_bytes", e.ID)
		}
	}
}
