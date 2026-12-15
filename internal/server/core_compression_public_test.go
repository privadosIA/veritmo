//go:build !private

package server

import (
	"net/http"
	"strings"
	"testing"
)

// The public build has no routes for the compression service's settings: they answer 404 like any unknown route.
func TestPublicBuildHasNoCompressionRoutes(t *testing.T) {
	s := newTestServer(t)
	other := "ctx" + "press"
	for _, r := range [][2]string{{http.MethodGet, "/api/settings/" + other}, {http.MethodPut, "/api/settings/" + other}, {http.MethodPost, "/api/settings/" + other + "/test"}} {
		if code, body := usageDo(t, s, r[0], r[1], `{}`); code != http.StatusNotFound {
			t.Errorf("%s %s: %d %s, want 404", r[0], r[1], code, body)
		}
	}
}

// The public usage report has no block about compression.
func TestPublicUsageHasNoCompressionBlock(t *testing.T) {
	s := newTestServer(t)
	s.usage.RecordCall(usageCall("gemma", false, ""), nil)
	code, body := usageDo(t, s, http.MethodGet, "/api/usage", "")
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if strings.Contains(string(body), "compression") {
		t.Errorf("the answer mentions compression: %s", body)
	}
}

// The description a public build serves has no path, schema or word of the compression service, even when the build is made from the private tree.
func TestPublicOpenAPIHasNothingOfTheCompressionService(t *testing.T) {
	s := newTestServer(t)
	code, body := usageDo(t, s, http.MethodGet, "/api/openapi.json", "")
	if code != http.StatusOK {
		t.Fatalf("%d", code)
	}
	text := strings.ToLower(string(body))
	for _, w := range []string{"ctx" + "press", "llm" + "lingua", "usagecompression", `"compression":`} {
		if strings.Contains(text, w) {
			t.Errorf("the public description says %q", w)
		}
	}
}
