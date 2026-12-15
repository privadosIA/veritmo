package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// guarded serves h as a server listening on addr with the given allowed hosts and CORS origins, and says whether the handler behind the guards ran.
func guarded(t *testing.T, addr string, hosts []string, origins ...string) (http.Handler, *bool) {
	t.Helper()
	called := new(bool)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { *called = true; w.WriteHeader(http.StatusOK) })
	policy := newCORSPolicy(origins)
	return hostGuard(addr, hosts, crossSiteWriteGuard(policy, corsMiddleware(policy, inner))), called
}

func send(h http.Handler, method, host, path string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader("{}"))
	req.Host = host
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHostGuard_OnLoopbackOnlyTheNamesOfThisMachineAndTheListedOnes(t *testing.T) {
	h, called := guarded(t, "127.0.0.1:4666", []string{"veritmo.casa:4666"})
	for _, host := range []string{"localhost:4666", "127.0.0.1:4666", "[::1]:4666", "LOCALHOST", "veritmo.casa:4666", "veritmo.casa"} {
		*called = false
		if rec := send(h, "GET", host, "/api/health", nil); rec.Code != 200 || !*called {
			t.Errorf("Host %q: %d, handler ran %v", host, rec.Code, *called)
		}
	}
	for _, host := range []string{"evil.example:4666", "evil.example", "127.0.0.1.evil.example:4666", "192.168.1.5:4666"} {
		*called = false
		rec := send(h, "GET", host, "/api/health", nil)
		if rec.Code != http.StatusMisdirectedRequest || *called || !strings.Contains(rec.Body.String(), "host_not_allowed") {
			t.Errorf("Host %q: %d, handler ran %v, %s", host, rec.Code, *called, rec.Body.String())
		}
	}
	// the page too, not only the API: a rebinding page reads the dashboard's files as well
	if rec := send(h, "GET", "evil.example:4666", "/", nil); rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("the root with a foreign Host: %d", rec.Code)
	}
}

func TestHostGuard_OffLoopbackItIsOffUnlessNamesAreListed(t *testing.T) {
	h, _ := guarded(t, "0.0.0.0:4666", nil)
	if rec := send(h, "GET", "anything.example", "/api/health", nil); rec.Code != 200 {
		t.Errorf("off loopback with no list: %d (the token protects it)", rec.Code)
	}
	h, _ = guarded(t, ":4666", []string{"veritmo.example.com"})
	if rec := send(h, "GET", "veritmo.example.com", "/api/health", nil); rec.Code != 200 {
		t.Errorf("a listed name: %d", rec.Code)
	}
	if rec := send(h, "GET", "other.example", "/api/health", nil); rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("an unlisted name with a list: %d", rec.Code)
	}
	// off loopback, localhost is not listed, so it is not special
	if rec := send(h, "GET", "localhost:4666", "/api/health", nil); rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("localhost off loopback with a list that lacks it: %d", rec.Code)
	}
}

func TestCrossSiteWrites_AreRefusedBeforeTheHandler(t *testing.T) {
	h, called := guarded(t, "127.0.0.1:4666", nil, "http://ui.example:4200")
	const host = "localhost:4666"
	cases := []struct {
		name   string
		method string
		hdr    map[string]string
		want   int
		ran    bool
	}{
		{"same-origin POST", "POST", map[string]string{"Origin": "http://localhost:4666"}, 200, true},
		{"allowed CORS origin POST", "POST", map[string]string{"Origin": "http://ui.example:4200"}, 200, true},
		{"foreign origin text/plain POST", "POST", map[string]string{"Origin": "http://evil.example", "Content-Type": "text/plain"}, 403, false},
		{"foreign origin DELETE", "DELETE", map[string]string{"Origin": "http://evil.example"}, 403, false},
		{"origin null", "POST", map[string]string{"Origin": "null"}, 403, false},
		{"cross-site mark without Origin", "PUT", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403, false},
		{"a program: no Origin", "POST", nil, 200, true},
		{"same-origin mark", "POST", map[string]string{"Sec-Fetch-Site": "same-origin"}, 200, true},
		{"GET from a foreign origin is served", "GET", map[string]string{"Origin": "http://evil.example"}, 200, true},
		{"preflight of a foreign origin passes without headers", "OPTIONS", map[string]string{"Origin": "http://evil.example", "Access-Control-Request-Method": "POST"}, 200, true},
	}
	for _, c := range cases {
		*called = false
		rec := send(h, c.method, host, "/api/projects", c.hdr)
		if rec.Code != c.want || *called != c.ran {
			t.Errorf("%s: %d (want %d), handler ran %v (want %v)", c.name, rec.Code, c.want, *called, c.ran)
		}
	}
	// the foreign GET and preflight get no CORS headers, as before
	rec := send(h, "GET", host, "/api/projects", map[string]string{"Origin": "http://evil.example"})
	for k := range rec.Header() {
		if strings.HasPrefix(k, "Access-Control-") {
			t.Errorf("a foreign GET got %s", k)
		}
	}
	// a write outside /api/ is not the API's business
	*called = false
	if rec := send(h, "POST", host, "/somewhere", map[string]string{"Origin": "http://evil.example"}); rec.Code != 200 || !*called {
		t.Errorf("a write outside /api/: %d", rec.Code)
	}
}

func TestTheServerHandlerHasTheGuards(t *testing.T) {
	s := newTestServer(t)
	s.cfg.Addr = "127.0.0.1:4666"
	h := s.ListenHandler()
	if rec := send(h, "GET", "evil.example:4666", "/api/health", nil); rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("rebinding: %d", rec.Code)
	}
	if rec := send(h, "GET", "localhost:4666", "/api/health", nil); rec.Code != 200 {
		t.Errorf("the dashboard's own name: %d", rec.Code)
	}
	if rec := send(h, "POST", "localhost:4666", "/api/install/uninstall", map[string]string{"Origin": "http://evil.example"}); rec.Code != http.StatusForbidden {
		t.Errorf("an uninstall from a foreign page: %d", rec.Code)
	}
}

// A write whose body is one a page sends without a preflight (text/plain, a form, no type) is refused before any handler on every route that writes.
func TestEveryWriteRouteRefusesABodyThatIsNotSaidToBeJSON(t *testing.T) {
	s := newAuthServer(t)
	h := s.Handler()
	n := 0
	for _, p := range s.patterns {
		method, path, _ := strings.Cut(p, " ")
		if method != "POST" && method != "PUT" && method != "PATCH" && method != "DELETE" {
			continue
		}
		n++
		path = strings.NewReplacer("{id}", "x", "{path...}", "a/b").Replace(path)
		for _, ct := range []string{"text/plain", "text/plain;charset=UTF-8", "application/x-www-form-urlencoded"} {
			req := httptest.NewRequest(method, path, strings.NewReader(`{"mode":"all"}`))
			req.Header.Set("Authorization", "Bearer "+testToken)
			req.Header.Set("Content-Type", ct)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnsupportedMediaType {
				t.Errorf("%s with Content-Type %q: %d, want 415", p, ct, rec.Code)
			}
		}
	}
	if n < 20 {
		t.Fatalf("only %d writing routes were walked", n)
	}
	// without the token the answer is still the 401, not what is wrong with the body
	req := httptest.NewRequest("POST", "/api/generations", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Errorf("no token and a text/plain body: %d, want 401", rec.Code)
	}
}

func TestABodyWithNoContentIsNotTheGuardsBusiness(t *testing.T) {
	h := bodyNeedsPreflight(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, c := range []struct {
		method, path, ct, body string
		want                   int
	}{
		{"POST", "/api/x", "application/json", `{}`, 200},
		{"POST", "/api/x", "application/json; charset=utf-8", `{}`, 200},
		{"POST", "/api/x", "multipart/form-data; boundary=a", `x`, 200},
		{"PUT", "/api/x", "image/png", `x`, 200},
		{"POST", "/api/x", "", "", 200}, // no body, no type: curl -X POST
		{"PUT", "/api/x", "", `x`, 200}, // a file the browser left without a type
		{"GET", "/api/x", "text/plain", `x`, 200},
		{"POST", "/other", "text/plain", `x`, 200},
		{"POST", "/api/x", "text/plain", `x`, 415},
	} {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		if c.body == "" {
			req = httptest.NewRequest(c.method, c.path, nil)
		}
		if c.ct != "" {
			req.Header.Set("Content-Type", c.ct)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %s %q: %d, want %d", c.method, c.path, c.ct, rec.Code, c.want)
		}
	}
}

func TestUninstallIsOnlyForTheLocalUser(t *testing.T) {
	plan := func(s *Server, remote string, hdr map[string]string) int {
		req := httptest.NewRequest("POST", "/api/install/uninstall/plan", strings.NewReader(`{"mode":"all"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = remote
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		return rec.Code
	}
	// no token (the server is on loopback, or --insecure-no-auth): only a loopback address, and not through a proxy
	s := newTestServer(t)
	if code := plan(s, "10.0.0.7:5000", nil); code != http.StatusForbidden {
		t.Errorf("a LAN machine without a token: %d, want 403", code)
	}
	if code := plan(s, "127.0.0.1:5000", map[string]string{"X-Forwarded-For": "10.0.0.7"}); code != http.StatusForbidden {
		t.Errorf("through a proxy on this machine: %d, want 403", code)
	}
	if code := plan(s, "[::1]:5000", nil); code == http.StatusForbidden {
		t.Errorf("loopback IPv6: refused")
	}
	if code := plan(s, "127.0.0.1:5000", nil); code == http.StatusForbidden {
		t.Errorf("loopback: refused")
	}
	// with a token, whoever shows it is the owner whatever the address
	a := newAuthServer(t)
	if code := plan(a, "10.0.0.7:5000", map[string]string{"Authorization": "Bearer " + testToken}); code == http.StatusForbidden || code == 401 {
		t.Errorf("a LAN machine with the token: %d", code)
	}
	if code := plan(a, "10.0.0.8:5000", nil); code != 401 {
		t.Errorf("a LAN machine with no token on a server that has one: %d, want 401", code)
	}
}
