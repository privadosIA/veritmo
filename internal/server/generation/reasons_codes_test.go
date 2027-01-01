package generation

import (
	"os"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/platform/reason"
	"veritmo/internal/server/workspace"
	"veritmo/internal/video/videoedit"
)

// contractEnum is the list of a schema of the contract.
func contractEnum(t *testing.T, schema string) string {
	t.Helper()
	raw, err := os.ReadFile("../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(raw), "\n    "+schema+":\n")
	_, after, ok := strings.Cut(after, "enum: [")
	list, _, closed := strings.Cut(after, "]")
	if !found || !ok || !closed {
		t.Fatalf("the contract has no %s", schema)
	}
	return list
}

// A screen translates the errors of a run and the notes of a result by code: the contract lists them, all and no other.
func TestRunCodes_TheContractListsThem(t *testing.T) {
	// the reasons of a motion-control run, how a run can end with none, and what any run can lack
	errorCodes := slices.Concat(videoedit.ReasonCodes, []string{workspace.EndServerStopped, workspace.EndCancelled, workspace.EndResultGone,
		reason.DiskFull, reason.EngineUnavailable})
	for schema, want := range map[string][]string{"ErrorCode": errorCodes, "NoteCode": videoedit.NoteCodes} {
		if got := contractEnum(t, schema); got != strings.Join(want, ", ") {
			t.Errorf("%s: contract [%s], server [%s]", schema, got, strings.Join(want, ", "))
		}
	}
}
