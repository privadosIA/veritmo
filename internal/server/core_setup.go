package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"veritmo/internal/server/api"
	"veritmo/internal/setup"
)

// setupCookie carries the access token of the setup page once it was let in: the files the browser asks for by itself (the scripts, the stylesheet, the
// fonts, the pictures of a benchmark) cannot send a header.
const setupCookie = "veritmo_setup"

// setupAccess is the door of /setup/ (spec headless-install: "the setup page is available from the server after any install"). With an access token the whole
// page is behind it, the page itself too: the token comes as a Bearer header, as X-Setup-Token, in the `t` parameter of a GET (the address the person opens,
// which also leaves a cookie for what the browser asks for after) or in that cookie. Without a token (loopback only) it is open like the API, with the Host check
// and the guard of writes from other sites in front. A wrong or missing token counts as a failed attempt, like in the API.
func (s *Server) setupAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.enabled {
			if s.setupBusy(w, r) {
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		viaAddress := false
		ok := false
		if h := r.Header.Get("Authorization"); len(h) > len("Bearer ") && h[:len("Bearer ")] == "Bearer " {
			ok = s.auth.tokenMatches(h[len("Bearer "):])
		}
		if !ok {
			if tok := r.Header.Get("X-Setup-Token"); tok != "" {
				ok = s.auth.tokenMatches(tok)
			}
		}
		if !ok && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			if tok := r.URL.Query().Get("t"); tok != "" && s.auth.tokenMatches(tok) {
				ok, viaAddress = true, true
			}
		}
		if !ok {
			if c, err := r.Cookie(setupCookie); err == nil && s.auth.tokenMatches(c.Value) {
				ok = true
			}
		}
		if !ok {
			if s.auth.failures.failed(remoteHost(r), s.auth.now()) {
				w.Header().Set("Retry-After", strconv.Itoa(int(failureSpan/time.Second)))
				api.WriteError(w, http.StatusTooManyRequests, api.CodeTooManyAttempts, "too many failed attempts from this address: wait a minute")
				return
			}
			w.Header().Set("WWW-Authenticate", "Bearer")
			api.WriteError(w, http.StatusUnauthorized, codeUnauthorized, "missing or invalid access token: open /setup/?t=<token>")
			return
		}
		if s.setupBusy(w, r) {
			return
		}
		if viaAddress {
			http.SetCookie(w, &http.Cookie{Name: setupCookie, Value: r.URL.Query().Get("t"), Path: "/setup/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		next.ServeHTTP(w, r)
	})
}

// setupBusy answers 409 and says so when the request is an install and the server cannot take one now: an install changes what it runs on, so not while it is
// rendering something, nor while `veritmo setup` installs in this folder.
func (s *Server) setupBusy(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost || r.URL.Path != "/setup/api/install" {
		return false
	}
	busyNow, activeIn := s.workspace.AnyBusy, setup.ActiveIn
	if s.installSeams.busy != nil {
		busyNow = s.installSeams.busy
	}
	if s.installSeams.activeIn != nil {
		activeIn = s.installSeams.activeIn
	}
	if what, busy := busyNow(); busy {
		api.WriteError(w, http.StatusConflict, "busy", "a run is going on ("+what+"): wait for it or cancel it first")
		return true
	}
	if a, active := activeIn(s.installDir()); active && a.PID != os.Getpid() {
		api.WriteError(w, http.StatusConflict, "busy", "veritmo setup is installing in this folder (pid "+strconv.Itoa(a.PID)+"): cancel it first")
		return true
	}
	return false
}

// connectLink is the short address of the app: `/?t=<token>`. With the right token it answers a small page that saves the connection in the browser (the app keeps it in
// the storage of this address, under the key the dashboards share) and goes to the app, so the person opens it already connected and without a window asking for the
// token; a connection to another server that the person saved is left alone. A wrong token is a failed attempt, like in the API, and gets the app as it is; without a token
// on the server there is nothing to save. The page is never cached and never sends the address on.
func (s *Server) connectLink(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.URL.Query().Get("t")
		if r.URL.Path != "/" || tok == "" || !s.auth.enabled || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			next.ServeHTTP(w, r)
			return
		}
		if !s.auth.tokenMatches(tok) {
			if s.auth.failures.failed(remoteHost(r), s.auth.now()) {
				w.Header().Set("Retry-After", strconv.Itoa(int(failureSpan/time.Second)))
				api.WriteError(w, http.StatusTooManyRequests, api.CodeTooManyAttempts, "too many failed attempts from this address: wait a minute")
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		quoted, _ := json.Marshal(tok) // JSON escapes what could close a script
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer"><title>Veritmo</title>
<script>
try {
  var raw = localStorage.getItem('lab.connection'), saved = raw ? JSON.parse(raw) : null;
  if (!saved || !saved.server) localStorage.setItem('lab.connection', JSON.stringify({ server: '', token: %s }));
} catch (e) {}
location.replace('/');
</script>
<noscript>Veritmo needs JavaScript. <a href="/">Open it</a>.</noscript>
`, quoted)
	})
}
