package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

var nextRemote atomic.Uint32

// stubSetup stands for the setup page: it answers what path it was asked for, so that the tests see what reached it (the real one is tested in internal/setup).
func stubSetup() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("setup:" + r.Method + ":" + r.URL.Path))
	})
}

func newSetupServer(t *testing.T, token string, mount bool) *Server {
	t.Helper()
	cfg := Config{Addr: "0.0.0.0:4666", ProjectsDir: t.TempDir(), DBPath: t.TempDir() + "/orchestrator.db", Token: token}
	if mount {
		cfg.Setup = stubSetup()
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func setupGet(h http.Handler, method, target string, hdr map[string]string, host string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader("{}"))
	if host != "" {
		req.Host = host
	}
	// every request comes from an address of its own, so that the limit of failed attempts (tested apart) does not get in the way; X-Test-Remote fixes one
	req.RemoteAddr = fmt.Sprintf("192.0.%d.%d:5555", (nextRemote.Add(1)/250)%250+1, nextRemote.Load()%250+1)
	if r := hdr["X-Test-Remote"]; r != "" {
		req.RemoteAddr = r + ":5555"
	}
	for k, v := range hdr {
		if k != "X-Test-Remote" {
			req.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSetupPage_WithTheTokenItIsServed(t *testing.T) {
	h := newSetupServer(t, testToken, true).ListenHandler()
	for name, c := range map[string]struct {
		target string
		hdr    map[string]string
	}{
		"in the address (how a person opens it)": {"/setup/?t=" + testToken, nil},
		"as a Bearer header":                     {"/setup/api/machine", map[string]string{"Authorization": "Bearer " + testToken}},
		"as the header of the page":              {"/setup/api/machine", map[string]string{"X-Setup-Token": testToken}},
		"in the address of a file":               {"/setup/api/benchmark/file?dir=x&name=y.png&t=" + testToken, nil},
	} {
		rec := setupGet(h, "GET", c.target, c.hdr, "")
		if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "setup:GET:/setup/") {
			t.Errorf("%s: %d %q", name, rec.Code, rec.Body.String())
		}
	}
}

func TestSetupPage_WithoutTheTokenIsRefusedThePageToo(t *testing.T) {
	h := newSetupServer(t, testToken, true).ListenHandler()
	for _, target := range []string{"/setup/", "/setup", "/setup/setup.js", "/setup/api/machine", "/setup/api/install"} {
		for _, hdr := range []map[string]string{nil, {"Authorization": "Bearer wrong"}, {"X-Setup-Token": "wrong"}} {
			rec := setupGet(h, "GET", target, hdr, "")
			if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "setup:") {
				t.Errorf("%s %v: %d %q", target, hdr, rec.Code, rec.Body.String())
			}
		}
	}
	// a token in the address is not taken for a write: it opens the page, it does not let a POST in
	if rec := setupGet(h, "POST", "/setup/api/install?t="+testToken, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a POST with the token in the address: %d", rec.Code)
	}
}

func TestSetupPage_TheAddressLeavesACookieForWhatTheBrowserAsksForAfter(t *testing.T) {
	h := newSetupServer(t, testToken, true).ListenHandler()
	rec := setupGet(h, "GET", "/setup/?t="+testToken, nil, "")
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == setupCookie {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value != testToken || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/setup/" {
		t.Fatalf("the cookie: %+v", cookie)
	}
	// with it, the script and the fonts the page asks for by itself go through
	rec = setupGet(h, "GET", "/setup/setup.js", map[string]string{"Cookie": cookie.String()}, "")
	if rec.Code != 200 {
		t.Errorf("a file with the cookie: %d", rec.Code)
	}
	// a wrong cookie is no better than no token, and sets nothing
	rec = setupGet(h, "GET", "/setup/setup.js", map[string]string{"Cookie": setupCookie + "=nope"}, "")
	if rec.Code != http.StatusUnauthorized || len(rec.Result().Cookies()) != 0 {
		t.Errorf("a wrong cookie: %d", rec.Code)
	}
}

func TestSetupPage_AWriteFromAnotherSiteIsRefusedEvenWithTheToken(t *testing.T) {
	h := newSetupServer(t, testToken, true).ListenHandler()
	auth := map[string]string{"X-Setup-Token": testToken}
	for name, hdr := range map[string]map[string]string{
		"Origin of another site":     {"Origin": "https://evil.example", "X-Setup-Token": testToken},
		"Sec-Fetch-Site":             {"Sec-Fetch-Site": "cross-site", "X-Setup-Token": testToken},
		"a form body (no preflight)": {"Content-Type": "application/x-www-form-urlencoded", "X-Setup-Token": testToken},
	} {
		rec := setupGet(h, "POST", "/setup/api/install", hdr, "")
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("%s: %d %q", name, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "setup:POST") {
			t.Errorf("%s reached the page", name)
		}
	}
	// the page's own write: same origin, JSON
	own := map[string]string{"Origin": "http://veritmo.example:4666", "Content-Type": "application/json", "X-Setup-Token": auth["X-Setup-Token"]}
	if rec := setupGet(h, "POST", "/setup/api/install", own, "veritmo.example:4666"); rec.Code != 200 {
		t.Errorf("a write from its own origin: %d %q", rec.Code, rec.Body.String())
	}
}

func TestSetupPage_AForeignHostIsRefusedOnLoopback(t *testing.T) {
	cfg := Config{Addr: "127.0.0.1:4666", ProjectsDir: t.TempDir(), DBPath: t.TempDir() + "/orchestrator.db", Setup: stubSetup()}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := s.ListenHandler()
	if rec := setupGet(h, "GET", "/setup/", nil, "localhost:4666"); rec.Code != 200 {
		t.Errorf("localhost: %d", rec.Code)
	}
	// DNS rebinding: a page on another name that points at this machine cannot read the setup (nor drive it)
	if rec := setupGet(h, "GET", "/setup/api/machine", nil, "evil.example:4666"); rec.Code != http.StatusMisdirectedRequest || strings.Contains(rec.Body.String(), "setup:") {
		t.Errorf("a foreign Host: %d %q", rec.Code, rec.Body.String())
	}
}

func TestSetupPage_WithNoTokenOnLoopbackItIsOpenLikeTheAPI(t *testing.T) {
	s, err := New(Config{Addr: "127.0.0.1:4666", ProjectsDir: t.TempDir(), DBPath: t.TempDir() + "/orchestrator.db", Setup: stubSetup()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if rec := setupGet(s.ListenHandler(), "GET", "/setup/", nil, "127.0.0.1:4666"); rec.Code != 200 {
		t.Errorf("%d", rec.Code)
	}
}

func TestSetupPage_WithoutItTheServerHasNoSetupPath(t *testing.T) {
	h := newSetupServer(t, testToken, false).ListenHandler()
	rec := setupGet(h, "GET", "/setup/?t="+testToken, nil, "")
	if strings.Contains(rec.Body.String(), "setup:") {
		t.Errorf("a server with no setup page answered one: %q", rec.Body.String())
	}
}

func TestSetupPage_TheFailedAttemptsAreLimitedLikeTheAPIs(t *testing.T) {
	h := newSetupServer(t, testToken, true).ListenHandler()
	var last int
	for i := 0; i < maxFailures+2; i++ {
		last = setupGet(h, "GET", "/setup/api/machine", map[string]string{"X-Setup-Token": "nope", "X-Test-Remote": "192.0.2.99"}, "").Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("after %d failures: %d", maxFailures+2, last)
	}
}

func TestSetupPage_AnInstallWaitsWhileTheServerIsRendering(t *testing.T) {
	for _, token := range []string{testToken, ""} { // with a token, and a server on loopback with none
		s := newSetupServer(t, token, true)
		hdr := map[string]string{"X-Setup-Token": token, "Content-Type": "application/json"}
		s.installSeams.busy = func() (string, bool) { return "a render", true }
		rec := setupGet(s.Handler(), "POST", "/setup/api/install", hdr, "")
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "a render") || strings.Contains(rec.Body.String(), "setup:POST") {
			t.Errorf("token %q, busy: %d %q", token, rec.Code, rec.Body.String())
		}
		// what only reads is not held back
		if rec := setupGet(s.Handler(), "GET", "/setup/api/machine", hdr, ""); rec.Code != 200 {
			t.Errorf("token %q, reading while busy: %d", token, rec.Code)
		}
		s.installSeams.busy = func() (string, bool) { return "", false }
		if rec := setupGet(s.Handler(), "POST", "/setup/api/install", hdr, ""); rec.Code != 200 {
			t.Errorf("token %q, not busy: %d %q", token, rec.Code, rec.Body.String())
		}
	}
}

func newConnectServer(t *testing.T, token string) *Server {
	t.Helper()
	web := t.TempDir()
	if err := os.WriteFile(web+"/index.html", []byte("<html>the app</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{Addr: "0.0.0.0:4666", ProjectsDir: t.TempDir(), DBPath: t.TempDir() + "/orchestrator.db", Token: token, WebDir: web})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestConnectLink_TheRightTokenSavesTheConnectionAndGoesToTheApp(t *testing.T) {
	h := newConnectServer(t, testToken).ListenHandler()
	rec := setupGet(h, http.MethodGet, "/?t="+testToken, nil, "")
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, "lab.connection") || !strings.Contains(body, `"`+testToken+`"`) || !strings.Contains(body, "location.replace('/')") {
		t.Fatalf("code %d, body %q", rec.Code, body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("the page must not be cached nor send the address on: %v", rec.Header())
	}
}

func TestConnectLink_AWrongTokenGetsTheAppAsItIs(t *testing.T) {
	h := newConnectServer(t, testToken).ListenHandler()
	rec := setupGet(h, http.MethodGet, "/?t=wrong", nil, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "the app") || strings.Contains(rec.Body.String(), "lab.connection") {
		t.Fatalf("code %d, body %q", rec.Code, rec.Body.String())
	}
}

func TestConnectLink_WithoutATokenOnTheServerThereIsNothingToSave(t *testing.T) {
	h := newConnectServer(t, "").ListenHandler()
	rec := setupGet(h, http.MethodGet, "/?t=anything", map[string]string{}, "localhost:4666")
	if strings.Contains(rec.Body.String(), "lab.connection") {
		t.Fatalf("it saved a token the server does not have: %q", rec.Body.String())
	}
}

func TestConnectLink_GuessingIsLimitedLikeInTheAPI(t *testing.T) {
	h := newConnectServer(t, testToken).ListenHandler()
	var last int
	for i := 0; i < 40; i++ {
		last = setupGet(h, http.MethodGet, "/?t=guess"+strconv.Itoa(i), map[string]string{"X-Test-Remote": "198.51.100.7"}, "").Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("after many wrong tokens the answer is %d, want 429", last)
	}
}
