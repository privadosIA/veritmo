package models

import (
	"strings"
	"testing"
)

func TestAssetKinds_LipsyncModelsAreListedButNotDownloadable(t *testing.T) {
	k, ok := FindKind("lipsync")
	if !ok || k.Dir == "" {
		t.Fatalf("kind = %+v, %v", k, ok)
	}
	if want := "export-lipsync-models.sh"; !strings.Contains(k.Note, want) || !strings.Contains(k.Note, "experimental") {
		t.Errorf("note = %q", k.Note)
	}
}
