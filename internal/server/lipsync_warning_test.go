package server

import (
	"os"
	"strings"
	"testing"

	"veritmo/internal/video/lipsync"
)

// Lip sync says what it is in the same words everywhere it is offered: the contract, the documentation, the dashboards' request and the sample answers.
func TestLipsyncWarning_IsInTheContractAndInTheDocumentation(t *testing.T) {
	for _, f := range []string{"openapi.yaml", "../../docs/LIPSYNC.md", "../../docs/SCENES_YAML.md", "../../docs/requests/dashboards-lab-lipsync.md"} {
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
