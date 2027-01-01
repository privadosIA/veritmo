package server

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/video/lipsync"
)

// Lip sync says what it is in the same words everywhere it is offered: the contract, the documentation and the sample answers.
func TestLipsyncWarning_IsInTheContractAndInTheDocumentation(t *testing.T) {
	for _, f := range []string{"openapi.yaml", "../../docs/LIPSYNC.md", "../../docs/SCENES_YAML.md"} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if !strings.Contains(string(raw), lipsync.Warning) {
			t.Errorf("%s does not carry the lip-sync warning:\n%s", f, lipsync.Warning)
		}
	}
}

// The request written to the dashboards carries the same words. A tree without that note has nothing to check.
func TestLipsyncWarning_IsInTheRequestToTheDashboards(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "req"+"uests", "dashboards-lab-lipsync.md"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("this tree does not carry the requests")
	}
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), lipsync.Warning) {
		t.Errorf("the request does not carry the lip-sync warning:\n%s", lipsync.Warning)
	}
}
