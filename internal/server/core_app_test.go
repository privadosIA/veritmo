package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"veritmo/internal/platform/folders"
	"veritmo/internal/setup"
)

func appServer(t *testing.T, token string, stop func()) *Server {
	t.Helper()
	s, err := New(Config{Addr: "127.0.0.1:0", ProjectsDir: t.TempDir(), DBPath: t.TempDir() + "/orchestrator.db", Token: token, Stop: stop})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

func appCall(s *Server, method, path, remote string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(`{}`))
	r.RemoteAddr = remote
	r.Header.Set("Content-Type", "application/json")
	if s.auth.enabled {
		r.Header.Set("Authorization", "Bearer "+testToken)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestShutdownStopsTheServerAfterAnsweringFromThisMachineWithAToken(t *testing.T) {
	var stopped atomic.Bool
	s := appServer(t, testToken, func() { stopped.Store(true) })
	w := appCall(s, "POST", "/api/shutdown", "127.0.0.1:50000", nil)
	if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), "stopping") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for i := 0; i < 50 && !stopped.Load(); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !stopped.Load() {
		t.Error("the server did not stop after it answered")
	}
}

func TestShutdownIsRefusedOffLoopbackThroughAProxyAndWithoutAToken(t *testing.T) {
	for _, c := range []struct {
		name, remote string
		token        string
		headers      map[string]string
	}{
		{"another machine", "192.168.1.20:5000", testToken, nil},
		{"a proxy on this machine", "127.0.0.1:50000", testToken, map[string]string{"X-Forwarded-For": "192.168.1.20"}},
		{"no access token", "127.0.0.1:50000", "", nil},
	} {
		var stopped atomic.Bool
		s := appServer(t, c.token, func() { stopped.Store(true) })
		w := appCall(s, "POST", "/api/shutdown", c.remote, c.headers)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: %d %s", c.name, w.Code, w.Body)
		}
		time.Sleep(450 * time.Millisecond)
		if stopped.Load() {
			t.Errorf("%s: the server stopped", c.name)
		}
	}
}

func TestShutdownNeedsTheTokenToBeShown(t *testing.T) {
	s := appServer(t, testToken, func() {})
	r := httptest.NewRequest("POST", "/api/shutdown", strings.NewReader(`{}`))
	r.RemoteAddr = "127.0.0.1:50000"
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("without the token: %d", w.Code)
	}
}

func TestShutdownOfAServerThatCannotStopItselfSaysSo(t *testing.T) {
	s := appServer(t, testToken, nil)
	if w := appCall(s, "POST", "/api/shutdown", "127.0.0.1:50000", nil); w.Code != http.StatusConflict {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

func TestBusySaysWhetherARunOrAnInstallIsGoingOn(t *testing.T) {
	s := appServer(t, testToken, func() {})
	s.installSeams.busy = func() (string, bool) { return "", false }
	s.installSeams.activeIn = func(string) (setup.Active, bool) { return setup.Active{}, false }
	if w := appCall(s, "GET", "/api/busy", "127.0.0.1:50000", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"busy":false`) {
		t.Errorf("idle: %d %s", w.Code, w.Body)
	}
	s.installSeams.busy = func() (string, bool) { return "a render", true }
	if w := appCall(s, "GET", "/api/busy", "127.0.0.1:50000", nil); !strings.Contains(w.Body.String(), `"busy":true`) || !strings.Contains(w.Body.String(), "a render") {
		t.Errorf("a run: %s", w.Body)
	}
	s.installSeams.busy = func() (string, bool) { return "", false }
	s.installSeams.activeIn = func(string) (setup.Active, bool) { return setup.Active{PID: 4242}, true }
	if w := appCall(s, "GET", "/api/busy", "127.0.0.1:50000", nil); !strings.Contains(w.Body.String(), `"busy":true`) || !strings.Contains(w.Body.String(), "install") {
		t.Errorf("an install: %s", w.Body)
	}
}

// The address the program says it listens on is the one it really has, even when --addr left the port to the system.
func TestOnListeningGivesTheRealAddress(t *testing.T) {
	got := make(chan string, 1)
	s, err := New(Config{Addr: "127.0.0.1:0", ProjectsDir: t.TempDir(), DBPath: t.TempDir() + "/orchestrator.db", OnListening: func(a net.Addr) { got <- a.String() }})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case addr := <-got:
		if !strings.HasPrefix(addr, "127.0.0.1:") || strings.HasSuffix(addr, ":0") {
			t.Errorf("a real port was expected: %q", addr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("OnListening was never called")
	}
	cancel()
	<-done
}

// Inside the app a change of folder asks the person to close the app and open it again, never to run a command in a terminal.
func TestFoldersRestartInTheAppSaysToCloseTheAppAndHasNoCommand(t *testing.T) {
	r := foldersRestartInApp()
	if r.How != "manual" || r.Command != "" || r.Text == nil {
		t.Fatalf("restart = %+v: want manual, with no command and with a text", r)
	}
	if !strings.Contains(r.Text.ES, "Cierra la app") || !strings.Contains(r.Text.EN, "Close the app") {
		t.Errorf("text = %+v: it must say to close the app", r.Text)
	}
	for _, w := range []string{"veritmo serve", "docker", "servidor", "server"} {
		if strings.Contains(strings.ToLower(r.Text.ES+r.Text.EN), w) {
			t.Errorf("the text names %q, which is not what a person inside the app does: %+v", w, r.Text)
		}
	}
}

func TestTheServerOfTheAppUsesTheRestartOfTheApp(t *testing.T) {
	for _, inApp := range []bool{true, false} {
		s, err := New(Config{Addr: "127.0.0.1:0", ProjectsDir: t.TempDir(), DBPath: t.TempDir() + "/orchestrator.db", InApp: inApp})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		t.Cleanup(s.Close)
		var restart func() folders.Restart
		s.folders.Bind(func(h *folders.Host) { restart = h.Restart })
		r := restart()
		says := r.Text != nil && strings.Contains(r.Text.ES, "Cierra la app")
		if says != inApp || (inApp && r.Command != "") {
			t.Errorf("InApp=%v: restart = %+v", inApp, r)
		}
	}
}
