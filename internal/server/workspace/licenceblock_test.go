package workspace

import (
	"net/http"
	"strings"
	"testing"

	"veritmo/internal/platform/settings"
	"veritmo/internal/project/config"
)

// A project that names MiniMax H3 as its animation engine is refused at launch until the licence of H3 is accepted on this server, with the territories and
// how the person accepts; one that names another engine, or none, is not asked for anything.
func TestLicenceBlock_AProjectWithH3NeedsItsLicenceAccepted(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	h3 := &config.Config{Defaults: config.Defaults{Animate: &config.Animate{Engine: config.EngineMiniMaxH3}}}
	lerr := licenceBlock(h3)
	if lerr == nil || lerr.Status != http.StatusUnprocessableEntity {
		t.Fatalf("H3 without the acceptance: %+v", lerr)
	}
	for _, part := range []string{"minimax-h3", "European Union", "United Kingdom", "South Korea", "United States", "accept_licence", "MiniMax H3 Community License"} {
		if !strings.Contains(lerr.Msg, part) {
			t.Errorf("the refusal names %q: %s", part, lerr.Msg)
		}
	}
	for _, other := range []*config.Config{
		{Defaults: config.Defaults{Animate: &config.Animate{Engine: config.EngineLTX}}},
		{Defaults: config.Defaults{Animate: &config.Animate{Engine: config.EngineWan}}},
		{},
	} {
		if lerr := licenceBlock(other); lerr != nil {
			t.Errorf("another engine needs no acceptance: %+v", lerr)
		}
	}
	if err := settings.AcceptLicence("minimax-h3-community", "t"); err != nil {
		t.Fatal(err)
	}
	if lerr := licenceBlock(h3); lerr != nil {
		t.Errorf("accepted: %+v", lerr)
	}
}
