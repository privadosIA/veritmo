package generation

import (
	"os"
	"strings"
	"testing"

	"veritmo/internal/video/videoedit"
)

// The screen translates by code: the contract lists the codes the server gives, all and no other.
func TestMotionReasons_TheContractListsTheCodes(t *testing.T) {
	raw, err := os.ReadFile("../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(raw), "    MotionReason:\n")
	_, after, ok := strings.Cut(after, "enum: [")
	list, _, closed := strings.Cut(after, "]")
	if !found || !ok || !closed {
		t.Fatal("the contract has no MotionReason")
	}
	if want := strings.Join(videoedit.ReasonCodes, ", "); list != want {
		t.Errorf("contract [%s], server [%s]", list, want)
	}
}
