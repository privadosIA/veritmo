package workspace

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// request serves a request with the given remote address and headers
func request(t *testing.T, s *testServer, method, path, remote string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, nil)
	r.RemoteAddr = remote
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func inInstallFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, InstallRecordFile), []byte(`{"version":1,"items":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	real, _ := os.Getwd() // the folder as the system names it (a temporary folder may be reached through a link)
	return real
}

func environmentInstall(t *testing.T, s *testServer, remote string, hdr map[string]string) InstallReport {
	t.Helper()
	w := request(t, s, http.MethodGet, "/api/environment", remote, hdr)
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var rep EnvironmentReport
	if err := json.Unmarshal(w.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	return rep.Install
}

func TestEnvironmentSaysWhenTheServerRunsInAnInstallAndHowToOpenItsPage(t *testing.T) {
	dir := inInstallFolder(t)
	s := newTestServer(t)
	in := environmentInstall(t, s, "127.0.0.1:5000", nil)
	if !in.Managed || in.Dir != dir || !in.CanOpen || !strings.Contains(in.Command, "veritmo setup --dir") || !strings.Contains(in.Command, dir) {
		t.Fatalf("%+v", in)
	}
}

func TestEnvironmentOfAFolderThatIsNotAnInstallOffersNothingToManage(t *testing.T) {
	t.Chdir(t.TempDir())
	s := newTestServer(t)
	in := environmentInstall(t, s, "127.0.0.1:5000", nil)
	if in.Managed || in.CanOpen || in.Command != "veritmo setup" {
		t.Fatalf("%+v", in)
	}
}

// A request from another machine, or one that a proxy forwarded, is told the command and cannot open the page: it would open on this machine, not on theirs.
func TestOnlyARequestFromThisMachineCanOpenThePage(t *testing.T) {
	inInstallFolder(t)
	s := newTestServer(t)
	for name, c := range map[string]struct {
		remote string
		hdr    map[string]string
	}{
		"another machine": {"192.168.1.20:5000", nil},
		"through a proxy": {"127.0.0.1:5000", map[string]string{"X-Forwarded-For": "203.0.113.7"}},
		"cloudflared":     {"127.0.0.1:5000", map[string]string{"Forwarded": "for=203.0.113.7"}},
	} {
		in := environmentInstall(t, s, c.remote, c.hdr)
		if in.CanOpen || !in.Managed || in.Command == "" {
			t.Errorf("%s: it still says the command: %+v", name, in)
		}
		if w := request(t, s, http.MethodPost, "/api/install/manage", c.remote, c.hdr); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}

func TestOpeningThePageOfAFolderThatIsNotAnInstallIsRefused(t *testing.T) {
	t.Chdir(t.TempDir())
	s := newTestServer(t)
	if w := request(t, s, http.MethodPost, "/api/install/manage", "127.0.0.1:5000", nil); w.Code != http.StatusConflict {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

// The page is started with `setup --no-browser --dir <folder>` and its address read from what it prints; asking twice reuses it.
func TestOpeningThePageStartsSetupAndReusesIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for veritmo is a shell script")
	}
	dir := inInstallFolder(t)
	script := filepath.Join(t.TempDir(), "veritmo")
	body := "#!/bin/sh\necho \"args: $@\" >&2\necho \"Veritmo setup: nothing is downloaded or written until you confirm it on the page.\"\necho \"Open http://127.0.0.1:43210/?t=abc123\"\nexec sleep 30\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	old := manageExecutable
	manageExecutable = func() (string, error) { return script, nil }
	t.Cleanup(func() {
		manageExecutable = old
		managePage.mu.Lock()
		if managePage.cmd != nil {
			_ = managePage.cmd.Process.Kill()
		}
		managePage.mu.Unlock()
	})
	s := newTestServer(t)
	w := request(t, s, http.MethodPost, "/api/install/manage", "127.0.0.1:5000", nil)
	var out map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK || out["url"] != "http://127.0.0.1:43210/?t=abc123" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	managePage.mu.Lock()
	first := managePage.cmd
	managePage.mu.Unlock()
	w2 := request(t, s, http.MethodPost, "/api/install/manage", "127.0.0.1:5000", nil)
	managePage.mu.Lock()
	second := managePage.cmd
	managePage.mu.Unlock()
	if w2.Code != http.StatusOK || first == nil || first != second {
		t.Errorf("a second request reuses the page that is open: %d", w2.Code)
	}
	_ = dir
}

func TestEnvironmentSaysWhenTheInstallIsTheServerOnly(t *testing.T) {
	dir := inInstallFolder(t)
	s := newTestServer(t)
	if in := environmentInstall(t, s, "127.0.0.1:5000", nil); in.ServerOnly {
		t.Fatalf("a full install does not say it: %+v", in)
	}
	if err := os.WriteFile(filepath.Join(dir, InstallRecordFile), []byte(`{"version":1,"items":{},"server_only":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if in := environmentInstall(t, s, "127.0.0.1:5000", nil); !in.Managed || !in.ServerOnly {
		t.Fatalf("a server-only install says so: %+v", in)
	}
}
