package setup

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"veritmo/internal/platform/proc"
)

func init() {
	healthProbe = func(context.Context) bool { return false } // no server answers unless a test says so
	serverDirProbe = func(context.Context) string { return "" }
}

func serverAnswering(t *testing.T) {
	t.Helper()
	old := healthProbe
	healthProbe = func(context.Context) bool { return true }
	t.Cleanup(func() { healthProbe = old })
}

// a setup server whose default folder is an install folder with a record
func manageServer(t *testing.T, files map[string]string, items map[string][]string) (*Server, http.Handler, string) {
	t.Helper()
	dir := installFolder(t, files, items)
	f := &fakeEnv{dir: dir, free: 500 * gb, mach: noGPU}
	s, h := newTestServer(t, f)
	return s, h, dir
}

var twoItems = map[string][]string{"archive/sd/metal": {"bin/sd"}, "model/sd-1-5/": {"models/sd15.safetensors"}}
var twoFiles = map[string]string{"bin/sd": "engine", "models/sd15.safetensors": "model", "projects/p/scenes.yaml": "project: p", "models/own.bin": "mine"}

func TestManageListsWhatIsInstalledAndTheDataOfThePerson(t *testing.T) {
	s, h, dir := manageServer(t, twoFiles, twoItems)
	var m ManageState
	decode(t, call(h, s, "GET", "/setup/api/manage", nil), &m)
	if !m.Installed || m.Dir != dir || len(m.Items) != 2 || m.TotalBytes != int64(len("engine")+len("model")) {
		t.Fatalf("%+v", m)
	}
	var data []string
	for _, d := range m.Data {
		data = append(data, d.Path)
	}
	if !contains(data, "projects") || contains(data, "models/own.bin") {
		t.Errorf("the person's data is listed, and a model that was in the folder is not data: %v", data)
	}
	if m.Server.Running {
		t.Errorf("no server: %+v", m.Server)
	}
	// a folder with no record is not "installed": the page opens the wizard
	s2, h2 := newTestServer(t, &fakeEnv{})
	var none ManageState
	decode(t, call(h2, s2, "GET", "/setup/api/manage", nil), &none)
	if none.Installed {
		t.Errorf("a folder with no record: %+v", none)
	}
}

func TestRemoveDryRunSaysWhatWouldGoAndTouchesNothing(t *testing.T) {
	s, h, dir := manageServer(t, twoFiles, twoItems)
	var out struct{ Plan RemovalPlan }
	w := call(h, s, "POST", "/setup/api/remove", removeRequest{DryRun: true})
	decode(t, w, &out)
	if w.Code != 200 || len(out.Plan.Files) != 2 || out.Plan.FreedBytes != int64(len("engine")+len("model")) || !out.Plan.Everything {
		t.Fatalf("%d %+v", w.Code, out.Plan)
	}
	if !exists(dir, "bin/sd") || !exists(dir, RecordFile) {
		t.Error("a dry run removes nothing")
	}
}

func TestRemoveUninstallsAndKeepsTheDataUnlessAskedTo(t *testing.T) {
	s, h, dir := manageServer(t, twoFiles, twoItems)
	if w := call(h, s, "POST", "/setup/api/remove", removeRequest{}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if exists(dir, "bin/sd") || exists(dir, "models/sd15.safetensors") || exists(dir, RecordFile) {
		t.Error("what was installed is gone")
	}
	if !exists(dir, "projects/p/scenes.yaml") || !exists(dir, "models/own.bin") {
		t.Error("the data stays")
	}
}

func TestRemovingOneItemNeverTakesTheDataEvenIfAskedTo(t *testing.T) {
	s, h, dir := manageServer(t, twoFiles, twoItems)
	if w := call(h, s, "POST", "/setup/api/remove", removeRequest{Keys: []string{"archive/sd/metal"}, WithData: true}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if exists(dir, "bin/sd") || !exists(dir, "models/sd15.safetensors") {
		t.Error("only the item goes")
	}
	if !exists(dir, "projects/p/scenes.yaml") || !exists(dir, "models/own.bin") {
		t.Error("with_data does nothing on a partial removal")
	}
}

func TestRemoveRefusesWhenAServerThatIsNotKnownToBeOursAnswers(t *testing.T) {
	serverAnswering(t)
	s, h, dir := manageServer(t, twoFiles, twoItems)
	w := call(h, s, "POST", "/setup/api/remove", removeRequest{})
	if w.Code != http.StatusConflict || !exists(dir, "bin/sd") {
		t.Fatalf("a server runs: %d %s", w.Code, w.Body)
	}
	if w := call(h, s, "POST", "/setup/api/remove", removeRequest{IgnoreServer: true}); w.Code != 200 {
		t.Fatalf("when the person says it is not in the way: %d %s", w.Code, w.Body)
	}
	if exists(dir, "bin/sd") {
		t.Error("removed")
	}
}

func TestRemoveStopsTheServerOfTheInstallBeforeRemoving(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the process that stands for the server is sleep(1)")
	}
	serverAnswering(t) // something answers on the address: it must be recognised as the recorded one, not refused
	s, h, dir := manageServer(t, twoFiles, twoItems)
	cmd := exec.Command("sleep", "60")
	proc.Detach(cmd) // as the install starts its server: apart, in a group of its own
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reaped := make(chan struct{})
	go func() { _ = cmd.Wait(); close(reaped) }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	srv := &RecordedServer{PID: cmd.Process.Pid, Port: 4666}
	if st, err := proc.StartTime(cmd.Process.Pid); err == nil {
		srv.Started = st.UTC().Format(time.RFC3339Nano)
	}
	rec, _ := LoadRecord(dir)
	rec.Server = srv
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	if w := call(h, s, "POST", "/setup/api/remove", removeRequest{}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	select {
	case <-reaped:
	case <-time.After(10 * time.Second):
		t.Fatal("the server of the install was not stopped")
	}
	if exists(dir, "bin/sd") {
		t.Error("and then the install was removed")
	}
}

func TestAPidThatTheSystemGaveToAnotherProgramIsNotTakenForOurServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the process that stands for the server is sleep(1)")
	}
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	stale := &RecordedServer{PID: cmd.Process.Pid, Started: time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339Nano)} // it started long after
	if ownServerAlive(stale) {
		t.Error("the start time does not match: it is another program that has the pid now")
	}
	if p, err := os.FindProcess(cmd.Process.Pid); err != nil || p == nil {
		t.Fatal("the process is there")
	}
}

func TestRemoveOfAFolderWithNoRecordIsRefused(t *testing.T) {
	s, h := newTestServer(t, &fakeEnv{})
	if w := call(h, s, "POST", "/setup/api/remove", removeRequest{}); w.Code != http.StatusConflict {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

// The server of this folder, started by hand with its script, is known by the folder it says it runs in: it is not "an unknown server".
func TestAServerStartedByHandIsRecognisedByTheFolderItRunsIn(t *testing.T) {
	s, h, dir := manageServer(t, twoFiles, twoItems)
	serverAnswering(t)
	old := serverDirProbe
	t.Cleanup(func() { serverDirProbe = old })
	serverDirProbe = func(context.Context) string { return dir }
	var m ManageState
	decode(t, call(h, s, "GET", "/setup/api/manage", nil), &m)
	if !m.Server.Running || !m.Server.Here || m.Server.Ours || m.Server.URL != "http://127.0.0.1:4666/" {
		t.Errorf("it is this folder's, not one this page can stop: %+v", m.Server)
	}
	serverDirProbe = func(context.Context) string { return filepath.Join(t.TempDir(), "other") }
	m = ManageState{}
	decode(t, call(h, s, "GET", "/setup/api/manage", nil), &m)
	if !m.Server.Running || m.Server.Here {
		t.Errorf("a server of another folder is not this one: %+v", m.Server)
	}
}

func TestOpeningTheProductUsesTheServerThatRunsOrStartsOne(t *testing.T) {
	dir := installFolder(t, twoFiles, twoItems)
	f := &fakeEnv{dir: dir, free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	started := 0
	deps.Open = func(ctx context.Context, d string) (string, error) { started++; return "http://127.0.0.1:4666/", nil }
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	var r struct {
		URL     string `json:"url"`
		Started bool   `json:"started"`
	}
	decode(t, call(h, s, "POST", "/setup/api/manage/open", map[string]string{}), &r)
	if r.URL == "" || !r.Started || started != 1 {
		t.Errorf("no server answers: it is started: %+v %d", r, started)
	}
	serverAnswering(t)
	r.Started = true
	decode(t, call(h, s, "POST", "/setup/api/manage/open", map[string]string{}), &r)
	if r.URL != "http://127.0.0.1:4666/" || r.Started || started != 1 {
		t.Errorf("one that runs is used, not a second one: %+v %d", r, started)
	}
	empty := t.TempDir()
	if w := call(h, s, "POST", "/setup/api/manage/open", map[string]string{"dir": empty}); w.Code != http.StatusConflict {
		t.Errorf("nothing is started in a folder with no install: %d", w.Code)
	}
}

func TestOpeningTheProductWithoutAWayToStartItSaysSo(t *testing.T) {
	s, h, _ := manageServer(t, twoFiles, twoItems)
	if w := call(h, s, "POST", "/setup/api/manage/open", map[string]string{}); w.Code != http.StatusNotImplemented {
		t.Errorf("%d", w.Code)
	}
}

// The server of this folder that nobody recorded (started by hand with the start script) is found by the port it listens on and stopped before the folder is
// deleted: otherwise it lives on with its database open under a folder that is gone, and holds the port of the next install.
func TestRemoveStopsTheServerOfThisFolderThatNobodyRecorded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the process that stands for the server is sleep(1)")
	}
	serverAnswering(t)
	s, h, dir := manageServer(t, twoFiles, twoItems)
	oldDir, oldPID := serverDirProbe, listenerPID
	t.Cleanup(func() { serverDirProbe, listenerPID = oldDir, oldPID })
	serverDirProbe = func(context.Context) string { return dir } // it says it runs in this folder
	cmd := exec.Command("sleep", "60")
	proc.Detach(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reaped := make(chan struct{})
	go func() { _ = cmd.Wait(); close(reaped) }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	listenerPID = func(port int) (int, error) {
		if port != 4666 {
			t.Errorf("it is the port of a native install: %d", port)
		}
		return cmd.Process.Pid, nil
	}
	if w := call(h, s, "POST", "/setup/api/remove", removeRequest{}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	select {
	case <-reaped:
	case <-time.After(10 * time.Second):
		t.Fatal("the server of this folder was not stopped")
	}
	if exists(dir, "bin/sd") {
		t.Error("and then the install was removed")
	}
}

// ... but one of another folder, or one that cannot be told apart, is never stopped: the person is asked.
func TestRemoveDoesNotStopAServerItCannotVouchFor(t *testing.T) {
	serverAnswering(t)
	s, h, dir := manageServer(t, twoFiles, twoItems)
	oldDir, oldPID := serverDirProbe, listenerPID
	t.Cleanup(func() { serverDirProbe, listenerPID = oldDir, oldPID })
	listenerPID = func(int) (int, error) { t.Error("it must not even look for the process"); return 0, errors.New("no") }
	serverDirProbe = func(context.Context) string { return filepath.Join(t.TempDir(), "another") }
	if w := call(h, s, "POST", "/setup/api/remove", removeRequest{}); w.Code != http.StatusConflict {
		t.Errorf("a server of another folder: %d %s", w.Code, w.Body)
	}
	listenerPID = func(int) (int, error) { return 0, errors.New("no lsof") }
	serverDirProbe = func(context.Context) string { return dir } // this folder's, but the process cannot be found
	if w := call(h, s, "POST", "/setup/api/remove", removeRequest{}); w.Code != http.StatusConflict {
		t.Errorf("a process that cannot be found: %d %s", w.Code, w.Body)
	}
	if !exists(dir, "bin/sd") {
		t.Error("nothing was removed")
	}
}
