package settings

import (
	"slices"
	"testing"

	"veritmo/internal/platform/edition"
)

// The list of hosts says what really works: Civitai is on it only in an edition that downloads from it.
func TestTheListOfHostsSaysWhatTheEditionDownloadsFrom(t *testing.T) {
	want := edition.CivitaiEnabled()
	if got := slices.Contains(DefaultImportHosts, "civitai.com"); got != want {
		t.Errorf("civitai.com listed: %v, want %v (%v)", got, want, DefaultImportHosts)
	}
	for _, h := range []string{"civitai.com", "image.civitai.com", "CivitAI.com"} {
		if UsableImportHost(h) != want {
			t.Errorf("%s usable: %v, want %v", h, !want, want)
		}
	}
	if !UsableImportHost("huggingface.co") || !UsableImportHost("notcivitai.com") {
		t.Error("other hosts are always usable")
	}
}
