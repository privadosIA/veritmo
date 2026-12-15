package setup

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"veritmo/internal/platform/proc"
)

// writeNoteOf writes the note of an install that runs in another process: the parent of the test, which is alive and not this process.
func writeNoteOf(t *testing.T, dir, url, token string) int {
	t.Helper()
	pid := os.Getppid()
	a := Active{Dir: cleanDir(dir), PID: pid, URL: url, Token: token, At: time.Now().UTC().Format(time.RFC3339)}
	if st, err := proc.StartTime(pid); err == nil {
		a.Started = st.UTC().Format(time.RFC3339Nano)
	}
	path := activePath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(a)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path) })
	return pid
}

func TestAnActiveNoteIsPerFolderAndTheSecondClaimIsRefused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "veritmo")
	release, err := claimActive(dir, "http://127.0.0.1:1", "tok")
	if err != nil {
		t.Fatal(err)
	}
	if a, ok := ActiveIn(dir); !ok || a.PID != os.Getpid() || a.Token != "tok" {
		t.Fatalf("the install is listed: %+v %v", a, ok)
	}
	if got := Actives(); len(got) != 1 {
		t.Errorf("one install runs: %v", got)
	}
	if _, ok := ActiveIn(filepath.Join(t.TempDir(), "other")); ok {
		t.Error("another folder has no install")
	}
	release()
	if _, ok := ActiveIn(dir); ok {
		t.Error("after the release it is not listed")
	}
}

func TestAnotherProcessThatInstallsInTheFolderRefusesTheClaim(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "veritmo")
	pid := writeNoteOf(t, dir, "http://127.0.0.1:4777", "tok")
	_, err := claimActive(dir, "", "")
	var e ErrActive
	if !errors.As(err, &e) || e.Active.PID != pid || e.Active.URL != "http://127.0.0.1:4777" {
		t.Fatalf("the claim says who has the folder: %v", err)
	}
}

func TestTheNoteOfAProcessThatIsGoneIsIgnoredAndRemoved(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "veritmo")
	path := activePath(dir)
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	_ = os.WriteFile(path, []byte(`{"dir":"x","pid":2147483000,"at":"2026-01-01T00:00:00Z"}`), 0o600)
	if _, ok := ActiveIn(dir); ok {
		t.Fatal("a pid that does not exist is not an install")
	}
	release, err := claimActive(dir, "", "")
	if err != nil {
		t.Fatalf("a stale note does not block the folder: %v", err)
	}
	release()
	// the pid of another program that got the number later: the start time does not match
	pid := os.Getppid()
	_ = os.WriteFile(path, []byte(`{"dir":"x","pid":`+itoa(pid)+`,"started":"2001-01-01T00:00:00Z","at":"2026-01-01T00:00:00Z"}`), 0o600)
	if _, ok := ActiveIn(dir); ok {
		t.Error("a live pid with another start time is not the install")
	}
	if len(Actives()) != 0 {
		t.Error("the stale notes are not listed")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("Actives removes the stale note")
	}
}

func TestTheInstallRefusesAFolderWhereAnotherSetupInstalls(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	s, h := newTestServer(t, f)
	pid := writeNoteOf(t, f.dir, "http://127.0.0.1:4777", "tok")
	w := call(h, s, "POST", "/setup/api/install", Choices{Dir: f.dir, Features: []string{"pictures.sd15"}})
	var got struct {
		Code string
		PID  int
		Dir  string
	}
	decode(t, w, &got)
	if w.Code != http.StatusConflict || got.Code != "install-elsewhere" || got.PID != pid {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if f.ran.Load() != 0 {
		t.Error("nothing ran")
	}
	if w := call(h, s, "POST", "/setup/api/remove", map[string]any{"dir": f.dir}); w.Code != http.StatusConflict {
		t.Errorf("removing is refused too while another setup installs there: %d", w.Code)
	}
}

func TestTheInstallLeavesItsNoteWhileItRunsAndTakesItAwayAfter(t *testing.T) {
	f := &fakeEnv{dir: filepath.Join(t.TempDir(), "veritmo"), free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	started, release := make(chan struct{}), make(chan struct{})
	deps.Run = func(ctx context.Context, p Plan, o Options) error {
		close(started)
		<-release
		return nil
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	if w := call(h, s, "POST", "/setup/api/install", Choices{Dir: f.dir, Features: []string{"pictures.sd15"}}); w.Code != http.StatusAccepted {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	<-started
	if _, ok := ActiveIn(f.dir); !ok {
		t.Error("while it runs it is listed")
	}
	close(release)
	waitState(t, h, s, "done")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := ActiveIn(f.dir); !ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("when it ends the note is taken away")
}

func TestCancelActiveAsksThePageOfThatSetupWithItsToken(t *testing.T) {
	var gotToken, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken, gotPath = r.Header.Get("X-Setup-Token"), r.URL.Path
		w.Write([]byte(`{"cancelled":true}`))
	}))
	defer srv.Close()
	if err := CancelActive(context.Background(), Active{URL: srv.URL, Token: "sekret"}); err != nil {
		t.Fatal(err)
	}
	if gotToken != "sekret" || gotPath != "/setup/api/cancel" {
		t.Errorf("%q %q", gotToken, gotPath)
	}
	if err := CancelActive(context.Background(), Active{}); err == nil {
		t.Error("a note without an address cannot be reached")
	}
}
