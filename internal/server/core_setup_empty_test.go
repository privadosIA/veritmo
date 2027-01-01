package server

import (
	"net/http"
	"strings"
	"testing"
)

// While nothing is installed the root leads to the setup page, keeping what is in the address; once something is, the root is the front end's.
func TestRootLeadsToSetupUntilSomethingIsInstalled(t *testing.T) {
	installed := false
	s, err := New(Config{Addr: "0.0.0.0:4666", ProjectsDir: t.TempDir(), DBPath: t.TempDir() + "/orchestrator.db", Token: testToken,
		Setup: stubSetup(), Installed: func() bool { return installed }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := s.ListenHandler()
	for target, to := range map[string]string{"/": "/setup/", "/?t=" + testToken: "/setup/?t=" + testToken, "/index.html": "/setup/"} {
		rec := setupGet(h, "GET", target, nil, "")
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != to {
			t.Errorf("%s: %d to %q, want 302 to %q", target, rec.Code, rec.Header().Get("Location"), to)
		}
	}
	if rec := setupGet(h, "GET", "/api/health", nil, ""); rec.Code == http.StatusFound {
		t.Errorf("the API is not redirected: %d", rec.Code)
	}
	installed = true
	if rec := setupGet(h, "GET", "/", nil, ""); rec.Code != http.StatusOK {
		t.Errorf("installed: %d", rec.Code)
	}
}

// A person who opens /setup/ with no key is asked for it, and that is not counted as a failed attempt; a wrong key is.
func TestSetupPageAsksForTheKey(t *testing.T) {
	h := newSetupServer(t, testToken, true).ListenHandler()
	html := map[string]string{"Accept": "text/html", "X-Test-Remote": "192.0.2.7"}
	for i := 0; i < 30; i++ {
		rec := setupGet(h, "GET", "/setup/", html, "")
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `name="t"`) {
			t.Fatalf("request %d: %d %q", i, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "not right") {
			t.Fatal("it says the key is wrong when none was given")
		}
	}
	rec := setupGet(h, "GET", "/setup/?t=nope", html, "")
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "not right") {
		t.Errorf("a wrong key: %d %q", rec.Code, rec.Body.String())
	}
	if rec := setupGet(h, "GET", "/setup/?t="+testToken, html, ""); rec.Code != http.StatusOK {
		t.Errorf("the right key: %d", rec.Code)
	}
}
