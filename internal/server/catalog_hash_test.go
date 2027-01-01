package server

import (
	"regexp"
	"strings"
	"testing"
)

var (
	sha256Hex    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	pinnedOnHF   = regexp.MustCompile(`/resolve/[0-9a-f]{40}/`)
	fromHFPrefix = "https://huggingface.co/"
)

// The installer checks a model file against the catalog's SHA-256 (fetchModel): without one, whatever arrives is taken. A new file says its hash, and
// one from Hugging Face the revision it is the hash of, so that a later upload there does not stop the install. Both come from the repository's metadata
// (POST /api/models/{repo}/paths-info/{revision}: lfs.oid), with nothing to download.
func TestEveryCatalogFileIsPinnedByItsHash(t *testing.T) {
	for _, e := range Catalog() {
		for _, f := range e.Files {
			if f.URL == "" {
				continue
			}
			if !sha256Hex.MatchString(f.SHA256) {
				t.Errorf("%s: %s has no sha256", e.ID, f.Name)
			}
			if strings.HasPrefix(f.URL, fromHFPrefix) && !pinnedOnHF.MatchString(f.URL) {
				t.Errorf("%s: %s is not pinned to a revision: %s", e.ID, f.Name, f.URL)
			}
		}
	}
}
