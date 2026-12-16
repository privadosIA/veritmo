package setup

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func doneWithin(t *testing.T, s *Server, d time.Duration) bool {
	t.Helper()
	select {
	case <-s.Done():
		return true
	case <-time.After(d):
		return false
	}
}

func TestExitEndsTheSetupFromAnyScreenAndIsHarmlessTwice(t *testing.T) {
	f := &fakeEnv{}
	s, h := newTestServer(t, f)
	var a struct{ Exit, Installed bool }
	w := call(h, s, "POST", "/setup/api/exit", nil)
	decode(t, w, &a)
	if w.Code != http.StatusOK || !a.Exit || a.Installed {
		t.Errorf("exit: %d %s", w.Code, w.Body)
	}
	if !doneWithin(t, s, time.Second) {
		t.Fatal("Exit ends the setup")
	}
	if w := call(h, s, "POST", "/setup/api/exit", nil); w.Code != http.StatusOK {
		t.Errorf("exiting twice: %d", w.Code)
	}
	if f.ran.Load() != 0 {
		t.Error("nothing was installed")
	}
}

func TestExitDoesNotCutARunningInstall(t *testing.T) {
	f := &fakeEnv{dir: filepath.Join(t.TempDir(), "veritmo"), free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	started := make(chan struct{})
	deps.Run = func(ctx context.Context, p Plan, o Options) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	if w := call(h, s, "POST", "/setup/api/install", Choices{Dir: f.dir, Features: []string{"pictures.sd15"}}); w.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", w.Code, w.Body)
	}
	<-started
	var e struct{ Code string }
	w := call(h, s, "POST", "/setup/api/exit", nil)
	decode(t, w, &e)
	if w.Code != http.StatusConflict || e.Code != "install-running" {
		t.Errorf("exit while installing: %d %s", w.Code, w.Body)
	}
	if doneWithin(t, s, 50*time.Millisecond) {
		t.Fatal("Exit must not end the setup in the middle of an install: the page asks first")
	}
	call(h, s, "POST", "/setup/api/cancel", nil)
	waitState(t, h, s, "cancelled")
	if w := call(h, s, "POST", "/setup/api/exit", nil); w.Code != http.StatusOK {
		t.Errorf("exit after cancelling: %d", w.Code)
	}
}

func TestHeartbeatTimeoutEndsTheSetupOnlyWithNothingRunning(t *testing.T) {
	f := &fakeEnv{dir: filepath.Join(t.TempDir(), "veritmo"), free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	release := make(chan struct{})
	deps.Run = func(ctx context.Context, p Plan, o Options) error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	s.beatTimeout, s.beatFirst, s.beatTick = 150*time.Millisecond, 150*time.Millisecond, 10*time.Millisecond

	// the page is there: beating, the setup stays
	s.beat()
	go s.watchHeartbeat()
	for i := 0; i < 15; i++ {
		call(h, s, "POST", "/setup/api/heartbeat", nil)
		time.Sleep(20 * time.Millisecond)
	}
	if doneWithin(t, s, 0) {
		t.Fatal("a page that beats keeps the setup open")
	}
	// the tab is closed with an install running: it goes on, and ends only after
	if w := call(h, s, "POST", "/setup/api/install", Choices{Dir: f.dir, Features: []string{"pictures.sd15"}}); w.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", w.Code, w.Body)
	}
	if doneWithin(t, s, 500*time.Millisecond) {
		t.Fatal("no exit while an install is running")
	}
	close(release)
	waitState(t, h, s, "done")
	if !doneWithin(t, s, 2*time.Second) {
		t.Fatal("the tab is closed and nothing runs: the setup ends by itself")
	}
}

func TestHeartbeatNeverSeenWaitsTheLongGrace(t *testing.T) {
	s, _ := newTestServer(t, &fakeEnv{})
	s.beatTimeout, s.beatFirst, s.beatTick = 20*time.Millisecond, time.Hour, 5*time.Millisecond
	s.beat()
	go s.watchHeartbeat()
	if doneWithin(t, s, 150*time.Millisecond) {
		t.Error("the address may not have been opened yet: the first wait is the long one")
	}
	s.end()
}

// runThatAdds is a Run that finds an earlier item in the record, adds one of its own and waits to be stopped.
func lifecycleInstall(t *testing.T) (*Server, http.Handler, string, <-chan struct{}) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "veritmo")
	f := &fakeEnv{dir: dir, free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	started := make(chan struct{})
	deps.Run = func(ctx context.Context, p Plan, o Options) error {
		rec, _ := LoadRecord(dir)
		if err := os.WriteFile(filepath.Join(dir, "bin", "new.bin"), []byte("new"), 0o644); err != nil {
			return err
		}
		rec.Items["archive/new"] = RecordedItem{Files: []RecordedFile{{Path: "bin/new.bin", Size: 3}}}
		if err := rec.save(dir); err != nil {
			return err
		}
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	// an earlier install, and the person's own file
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "old.bin"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mine.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := Record{Version: 1, Items: map[string]RecordedItem{"archive/old": {Files: []RecordedFile{{Path: "bin/old.bin", Size: 3}}}}}
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	return s, s.Handler(), dir, started
}

func present(p string) bool { _, err := os.Stat(p); return err == nil }

func TestCancelAndRemoveTakesOnlyWhatThisRunAddedAndEnds(t *testing.T) {
	s, h, dir, started := lifecycleInstall(t)
	if w := call(h, s, "POST", "/setup/api/install", Choices{Dir: dir, Features: []string{"pictures.sd15"}}); w.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", w.Code, w.Body)
	}
	<-started
	var out struct {
		Cancelled, Exit bool
		Removed         []string
	}
	w := call(h, s, "POST", "/setup/api/cancel", map[string]any{"remove": true, "exit": true})
	decode(t, w, &out)
	if w.Code != http.StatusOK || !out.Cancelled || !out.Exit || len(out.Removed) != 1 || out.Removed[0] != "archive/new" {
		t.Fatalf("cancel and remove: %d %s", w.Code, w.Body)
	}
	if present(filepath.Join(dir, "bin", "new.bin")) {
		t.Error("what this run added is gone")
	}
	if !present(filepath.Join(dir, "bin", "old.bin")) {
		t.Error("what an earlier install put there stays")
	}
	if !present(filepath.Join(dir, "mine.txt")) {
		t.Error("the person's data stays")
	}
	rec, ok := LoadRecord(dir)
	if _, has := rec.Items["archive/old"]; !ok || !has || len(rec.Items) != 1 {
		t.Errorf("the record keeps the earlier item only: %+v", rec.Items)
	}
	if !doneWithin(t, s, time.Second) {
		t.Error("both choices end the program")
	}
}

func TestCancelAndKeepLeavesWhatWasDownloadedAndEnds(t *testing.T) {
	s, h, dir, started := lifecycleInstall(t)
	if w := call(h, s, "POST", "/setup/api/install", Choices{Dir: dir, Features: []string{"pictures.sd15"}}); w.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", w.Code, w.Body)
	}
	<-started
	w := call(h, s, "POST", "/setup/api/cancel", map[string]any{"exit": true})
	if w.Code != http.StatusOK {
		t.Fatalf("cancel and keep: %d %s", w.Code, w.Body)
	}
	if !present(filepath.Join(dir, "bin", "new.bin")) {
		t.Error("what was downloaded stays, to resume")
	}
	if !doneWithin(t, s, time.Second) {
		t.Error("both choices end the program")
	}
}

func TestCancelAndRemoveWithNothingFinishedRemovesNothing(t *testing.T) {
	f := &fakeEnv{dir: filepath.Join(t.TempDir(), "veritmo"), free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	started := make(chan struct{})
	deps.Run = func(ctx context.Context, p Plan, o Options) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	os.MkdirAll(filepath.Join(f.dir, "bin"), 0o755)
	os.WriteFile(filepath.Join(f.dir, "bin", "old.bin"), []byte("old"), 0o644)
	rec := Record{Version: 1, Items: map[string]RecordedItem{"archive/old": {Files: []RecordedFile{{Path: "bin/old.bin", Size: 3}}}}}
	rec.save(f.dir)
	call(h, s, "POST", "/setup/api/install", Choices{Dir: f.dir, Features: []string{"pictures.sd15"}})
	<-started
	w := call(h, s, "POST", "/setup/api/cancel", map[string]any{"remove": true, "exit": true})
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if !present(filepath.Join(f.dir, "bin", "old.bin")) {
		t.Error("with nothing added by this run, an empty list of keys must not mean everything")
	}
}

// Inside the desktop app (`veritmo setup --for-app`) the setup starts no server of its own and tells the app how it ended instead.
func forAppServer(t *testing.T) (*Server, http.Handler, *fakeEnv, *[]map[string]any) {
	t.Helper()
	f := &fakeEnv{mach: nvidia8GB, free: 500 * gb}
	f.dir = filepath.Join(t.TempDir(), "veritmo")
	deps := f.deps(t)
	var events []map[string]any
	deps.ForApp = true
	deps.OnEvent = func(e map[string]any) { events = append(events, e) }
	deps.Open = func(context.Context, string) (string, error) {
		t.Error("the app starts the server, not the setup")
		return "", nil
	}
	deps.Launcher = nil
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	return s, s.Handler(), f, &events
}

func TestForAppFinishStartsNothingAndSaysInstalledWithTheFolder(t *testing.T) {
	s, h, f, events := forAppServer(t)
	if w := call(h, s, "POST", "/setup/api/install", Choices{Dir: f.dir, Features: []string{"pictures.sd15"}}); w.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", w.Code, w.Body)
	}
	waitState(t, h, s, "done")
	var out struct {
		URL    string `json:"url"`
		ForApp bool   `json:"for_app"`
		Dir    string `json:"dir"`
	}
	w := call(h, s, "POST", "/setup/api/finish", nil)
	decode(t, w, &out)
	if w.Code != http.StatusOK || !out.ForApp || out.URL != "" || out.Dir != f.dir {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if f.finished.Load() != 0 {
		t.Error("the setup must not start a server in the app")
	}
	if len(*events) != 1 || (*events)[0]["event"] != "installed" || (*events)[0]["dir"] != f.dir {
		t.Errorf("the app is told the install is ready: %v", *events)
	}
	// leaving afterwards does not tell it a second, different thing
	call(h, s, "POST", "/setup/api/close", nil)
	call(h, s, "POST", "/setup/api/exit", nil)
	if len(*events) != 1 {
		t.Errorf("one event says how it ended: %v", *events)
	}
}

func TestForAppExitAndCancelSayExit(t *testing.T) {
	s, h, _, events := forAppServer(t)
	call(h, s, "POST", "/setup/api/exit", nil)
	call(h, s, "POST", "/setup/api/exit", nil)
	if len(*events) != 1 || (*events)[0]["event"] != "exit" {
		t.Errorf("exit: %v", *events)
	}
	s, h, _, events = forAppServer(t)
	if w := call(h, s, "POST", "/setup/api/cancel", map[string]any{"exit": true}); w.Code != http.StatusOK {
		t.Fatal(w.Code)
	}
	if len(*events) != 1 || (*events)[0]["event"] != "exit" {
		t.Errorf("cancel and exit: %v", *events)
	}
	// cancelling alone, with the setup staying open, says nothing
	s, h, _, events = forAppServer(t)
	call(h, s, "POST", "/setup/api/cancel", nil)
	if len(*events) != 0 {
		t.Errorf("a cancel that leaves the setup open is not an end: %v", *events)
	}
}

func TestForAppOpeningAnInstallFromTheManagementScreenSaysInstalledToo(t *testing.T) {
	s, _, _ := manageServer(t, twoFiles, twoItems)
	var events []map[string]any
	s.d.ForApp = true
	s.d.OnEvent = func(e map[string]any) { events = append(events, e) }
	s.d.Open = func(context.Context, string) (string, error) { t.Error("not the setup's business"); return "", nil }
	s.d.Launcher = nil
	var out struct {
		URL    string `json:"url"`
		ForApp bool   `json:"for_app"`
	}
	w := call(s.Handler(), s, "POST", "/setup/api/manage/open", map[string]string{"dir": s.d.DefaultDir})
	decode(t, w, &out)
	if w.Code != http.StatusOK || !out.ForApp || out.URL != "" || len(events) != 1 || events[0]["event"] != "installed" || events[0]["dir"] != s.d.DefaultDir {
		t.Fatalf("%d %s %v", w.Code, w.Body, events)
	}
}

func TestWithoutForAppNothingIsSaid(t *testing.T) {
	f := &fakeEnv{}
	s, h := newTestServer(t, f)
	s.d.OnEvent = func(map[string]any) { t.Error("not in the app") }
	call(h, s, "POST", "/setup/api/exit", nil)
}
