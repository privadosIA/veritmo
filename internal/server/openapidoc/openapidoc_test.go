package openapidoc

import (
	"strings"
	"testing"
)

const sample = `paths:
  /a: {}
  # private:start
  /secret:
    get: {}
  # private:end
  /b:
    required: [x, y]  # [private-line]
    # [public-line] required: [x]
`

func TestPublicLosesThePrivateBlocksAndLines(t *testing.T) {
	got := string(ForEditionOf([]byte(sample), false))
	want := "paths:\n  /a: {}\n  /b:\n    required: [x]\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestPrivateKeepsEveryByte(t *testing.T) {
	if got := string(ForEditionOf([]byte(sample), true)); got != sample {
		t.Error("the private document changed")
	}
}

// The real description of this build never carries a marker into a public document.
func TestNoMarkerSurvivesInThePublicDocument(t *testing.T) {
	got := string(ForEditionOf([]byte(sample), false))
	for _, m := range []string{"private:start", "private:end", "[private-line]", "[public-line]"} {
		if strings.Contains(got, m) {
			t.Errorf("%q left", m)
		}
	}
}
