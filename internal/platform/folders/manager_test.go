package folders

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"veritmo/internal/platform/media"
)

type fixture struct {
	t       *testing.T
	root    string
	install string
	db      string
	host    Host
	m       *Manager
	busy    []Busy
	exited  atomic.Int32
	stopped atomic.Int32
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	f := &fixture{t: t, root: root, install: filepath.Join(root, "install")}
	f.db = filepath.Join(f.install, ".orchestrator", "orchestrator.db")
	for _, d := range []string{filepath.Join(f.install, "models"), filepath.Join(f.install, "voices"), filepath.Join(f.install, "projects"), filepath.Join(f.install, ".orchestrator"), filepath.Join(f.install, "bin")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.restart()
	return f
}

// restart makes the manager the way a start of the server does: resolving the choice from the disk.
func (f *fixture) restart() {
	f.t.Helper()
	res := Resolve(Inputs{DBPath: f.db, Getenv: func(string) string { return "" }})
	f.host = Host{
		DBPath: f.db, InstallDir: f.install, Hostname: "pc-a", Resolved: res, ProjectsDir: filepath.Join(f.install, "projects"),
		Now: time.Now,
		Env: func() Env {
			e, _ := testEnvAt(f.t, f.root, f.install)
			return e
		},
		LocalLibrary: func() map[string]string { return map[string]string{} },
		Projects:     func() []string { return ProjectIDs(LayoutInside, filepath.Join(f.install, "projects")) },
		Busy:         func() []Busy { return f.busy },
		StopEngines: func(context.Context) []string {
			f.stopped.Add(1)
			return nil
		},
		Restart: func() Restart { return Restart{How: "automatic"} },
		Exit:    func(code int) { f.exited.Store(int32(code)) },
	}
	if res.ProjectsDir != "" {
		f.host.ProjectsDir = res.ProjectsDir // what serve does with a projects folder that was moved whole
	}
	f.m = NewManager(f.host)
	f.m.Applied(res)
}

func testEnvAt(t *testing.T, root, install string) (Env, string) {
	env := Env{
		GOOS: runtime.GOOS, Home: filepath.Join(root, "home"), InstallDir: install,
		ContainProgram: []string{install}, InsideProgram: []string{filepath.Join(install, "bin"), filepath.Join(install, ".orchestrator")},
		Free:      func(string) (uint64, uint64, error) { return 100 << 30, 200 << 30, nil },
		Mounts:    func() Mounts { return Mounts{Mounted: map[string]bool{}, Expected: map[string]bool{}} },
		CanLink:   func(string) bool { return true },
		IsNetwork: func(string) bool { return false },
	}
	return env, root
}

func (f *fixture) models(files map[string]string) {
	writeTree(f.t, filepath.Join(f.install, "models"), files)
}
func (f *fixture) voices(files map[string]string) {
	writeTree(f.t, filepath.Join(f.install, "voices"), files)
}
func (f *fixture) projects(files map[string]string) {
	writeTree(f.t, filepath.Join(f.install, "projects"), files)
}

func (f *fixture) change(role Role, dir string, mode Mode, accept ...string) (Job, error) {
	f.t.Helper()
	j, err := f.m.Change(context.Background(), ChangeRequest{Role: role, Dir: dir, Mode: mode, Accept: accept})
	if err == nil {
		f.m.Wait()
	}
	return j, err
}

func (f *fixture) state() State {
	j, _ := f.m.Job(context.Background())
	if j == nil {
		return ""
	}
	return j.State
}

func (f *fixture) fail(msg string) { f.t.Helper(); f.t.Fatal(msg) }

func refusal(t *testing.T, err error) *Refusal {
	t.Helper()
	var r *Refusal
	if !errors.As(err, &r) {
		t.Fatalf("a refusal was expected, got %v", err)
	}
	return r
}

var modelFiles = map[string]string{"sd/a.safetensors": strings.Repeat("a", 5000), "llm/b.gguf": strings.Repeat("b", 7000), "llm/config.json": `{"x":1}`}

func TestManager_ModelsCopyAndSwitchThenRestartThenDeleteTheOld(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	f.voices(map[string]string{"es.onnx": strings.Repeat("v", 900)})
	newDir := filepath.Join(f.root, "nas", "veritmo-models")

	j, err := f.change(Models, newDir, Copy)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if j.Role != Models || f.state() != StateRestartPending {
		t.Fatalf("the change ends waiting for the restart, got %s (%+v)", f.state(), j)
	}
	jj, _ := f.m.Job(context.Background())
	if !jj.Verified || jj.FilesDone != 4 || jj.BytesTotal == 0 {
		t.Fatalf("it was copied and checked: %+v", jj)
	}
	for rel, body := range modelFiles {
		if read(t, filepath.Join(newDir, filepath.FromSlash(rel))) != body {
			t.Errorf("%s was not copied", rel)
		}
	}
	if read(t, filepath.Join(newDir, "voices", "es.onnx")) != strings.Repeat("v", 900) {
		t.Error("the voices go with the models")
	}
	if f.stopped.Load() != 1 {
		t.Error("the engines are stopped before the switch")
	}
	// the choice is saved, nothing of the install changed, and the gate holds until the restart
	if c, _ := ReadChoice(f.db); c.Models == nil || c.Models.Dir != newDir {
		t.Fatalf("the choice: %+v", c)
	}
	if fi, _ := os.Lstat(filepath.Join(f.install, "models")); fi.Mode()&os.ModeSymlink != 0 {
		t.Error("the links are made at the start, not before")
	}
	if g := f.m.Gate(); !g.Models || g.Projects || g.Reason == "" {
		t.Errorf("until the restart nothing is downloaded: %+v", g)
	}
	if _, err := f.change(Models, filepath.Join(f.root, "otro"), Copy); refusal(t, err).Reason != "job_running" {
		t.Errorf("a second change while one waits: %v", err)
	}
	rs, restarting, err := f.m.Restart(context.Background())
	if err != nil || !restarting || rs.How != "automatic" {
		t.Fatalf("restart: %+v %v %v", rs, restarting, err)
	}
	time.Sleep(700 * time.Millisecond)
	if f.exited.Load() != 75 {
		t.Errorf("a service restarts with status 75: %d", f.exited.Load())
	}

	// the start after the restart
	f.restart()
	if f.state() != StateDone {
		t.Fatalf("the change is done once the server runs with the folder: %s", f.state())
	}
	if f.m.Gate().Models {
		t.Error("the gate is lifted")
	}
	notes := f.m.ReconcileAtStart(nil)
	if len(notes) != 0 {
		t.Errorf("notes: %v", notes)
	}
	for _, name := range []string{"models", "voices"} {
		got, err := os.Readlink(filepath.Join(f.install, name))
		want := newDir
		if name == "voices" {
			want = filepath.Join(newDir, "voices")
		}
		if err != nil || got != want {
			t.Errorf("%s must be a link to %s, got %q %v", name, want, got, err)
		}
	}
	if read(t, filepath.Join(f.install, "models.migrated", "sd", "a.safetensors")) != modelFiles["sd/a.safetensors"] {
		t.Error("the old folder was put aside, whole")
	}
	// again: nothing changes
	if n := f.m.ReconcileAtStart(nil); len(n) != 0 {
		t.Errorf("a second reconcile: %v", n)
	}

	// the old folder: said, and deleted only on its own act
	v, _ := f.m.View(context.Background())
	old := v.Folders[0].Old
	if old == nil || old.Dir != filepath.Join(f.install, "models.migrated") || old.Bytes < 12000 || !old.Verified || !old.CanDelete {
		t.Fatalf("the old folder: %+v", old)
	}
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: "/otra/cosa"}); err == nil {
		t.Fatal("the path has to be typed as it is")
	}
	out, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: old.Dir})
	if err != nil {
		t.Fatalf("%v", err)
	}
	if out.Files != 4 || len(out.Left) != 0 {
		t.Errorf("removed: %+v", out)
	}
	if _, err := os.Stat(filepath.Join(f.install, "models.migrated")); !os.IsNotExist(err) {
		t.Error("the old folder is gone")
	}
	if read(t, filepath.Join(newDir, "llm", "b.gguf")) != modelFiles["llm/b.gguf"] {
		t.Error("the new folder is whole")
	}
}

func TestManager_RefusesWhatIsGoingOnAndWhatIsLocked(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	dir := filepath.Join(f.root, "n")
	f.busy = []Busy{{Kind: "run", ID: "r1", Project: "demo"}}
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: dir, Mode: Copy})
	if r := refusal(t, err); r.Status != 409 || r.Reason != "busy" || len(r.Busy) != 1 || r.Busy[0].Project != "demo" {
		t.Fatalf("a run in progress is named: %+v", r)
	}
	f.busy = nil
	// a folder that is refused says why
	_, err = f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: "models", Mode: Copy})
	if r := refusal(t, err); r.Status != 422 || !has(r.Problems, CodeNotAbsolute) {
		t.Fatalf("not absolute: %+v", r)
	}
	_, err = f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: "/", Mode: Copy})
	if r := refusal(t, err); !has(r.Problems, CodeRoot) {
		t.Fatalf("root: %+v", r)
	}
	// locked
	f.host.Resolved = Resolve(Inputs{DBPath: f.db, LockFlag: true, ModelsFlag: filepath.Join(f.root, "fijo"), Getenv: func(string) string { return "" }})
	lm := NewManager(f.host)
	_, err = lm.Change(context.Background(), ChangeRequest{Role: Models, Dir: dir, Mode: Copy})
	if r := refusal(t, err); r.Reason != "locked" || !strings.Contains(r.Message, LockFlag) {
		t.Fatalf("locked says by what: %+v", r)
	}
	if v, _ := lm.View(context.Background()); !v.Locked || v.LockedBy != LockFlag || !v.Folders[0].Locked || v.Folders[0].Source != FromFlag {
		t.Errorf("the view says so: %+v", v)
	}
}

func TestManager_ADiskThatFillsAndADestinationThatGoesAwayChangeNothing(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	dir := filepath.Join(f.root, "nuevo")

	f.host.FS = &faultFS{fullAfter: 6000}
	f.m = NewManager(f.host)
	_, err := f.change(Models, dir, Copy)
	if err != nil {
		t.Fatal(err)
	}
	j, _ := f.m.Job(context.Background())
	if j.State != StateFailed || j.Error == nil || j.Error.Code != CodeNoRoom {
		t.Fatalf("a full disk: %+v", j)
	}
	if c, _ := ReadChoice(f.db); c.Models != nil {
		t.Errorf("nothing was chosen: %+v", c)
	}
	if len(leftovers(t, dir)) != 0 {
		t.Errorf("no half file: %v", leftovers(t, dir))
	}
	if g := f.m.Gate(); g.Models || g.Projects {
		t.Errorf("the gate is lifted after a failure: %+v", g)
	}
	for rel, body := range modelFiles {
		if read(t, filepath.Join(f.install, "models", filepath.FromSlash(rel))) != body {
			t.Errorf("the source is untouched: %s", rel)
		}
	}

	// the destination goes away half way: an unmounted network folder is an empty folder without its mark
	dir2 := filepath.Join(f.root, "nas")
	f.host.FS = &faultFS{vanishAfter: 1, vanish: func() { _ = os.Remove(filepath.Join(dir2, media.Marker)) }}
	f.m = NewManager(f.host)
	f.change(Models, dir2, Copy)
	j, _ = f.m.Job(context.Background())
	if j.State != StateFailed || j.Error == nil || j.Error.Code != "destination_lost" {
		t.Fatalf("a destination that is gone: %+v", j)
	}
	if c, _ := ReadChoice(f.db); c.Models != nil {
		t.Errorf("nothing was chosen: %+v", c)
	}
}

func TestManager_CutHalfWayAndContinue(t *testing.T) {
	f := newFixture(t)
	big := map[string]string{}
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		big["m/"+n+".safetensors"] = strings.Repeat(n, 3<<20)
	}
	f.models(big)
	dir := filepath.Join(f.root, "nuevo")
	slow := &slowFS{}
	f.host.FS = slow
	f.m = NewManager(f.host)

	if _, err := f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: dir, Mode: Copy}); err != nil {
		t.Fatal(err)
	}
	slow.waitFor(2)
	j, err := f.m.Cancel(context.Background())
	if err != nil || j.State != StateCancelled {
		t.Fatalf("cut: %+v %v", j, err)
	}
	if len(leftovers(t, dir)) != 0 {
		t.Errorf("a cut leaves no half file: %v", leftovers(t, dir))
	}
	if c, _ := ReadChoice(f.db); c.Models != nil {
		t.Error("a cut changes nothing")
	}
	jj, _ := f.m.Job(context.Background())
	if !jj.CanResume {
		t.Error("it can be continued")
	}
	// what was copied before the cut stays in the new folder, and the job says how much (the screen must not show 0 of N)
	if jj.FilesTotal != len(big) || jj.FilesDone < 1 || jj.BytesDone < 3<<20 || jj.BytesTotal == 0 {
		t.Errorf("a cut job keeps its count: %+v", jj)
	}
	// the server restarts in the middle of it all: the job is what the file says
	slow.release()
	f.restart()
	f.host.FS = slow
	f.m = NewManager(f.host)
	if _, err := f.m.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.m.Wait()
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("continued to the end: %+v", j)
	}
	for rel, body := range big {
		if read(t, filepath.Join(dir, filepath.FromSlash(rel))) != body {
			t.Errorf("%s differs", rel)
		}
	}
	jj, _ = f.m.Job(context.Background())
	if jj.ID != j.ID {
		t.Error("it is the same job that went on")
	}
}

func TestManager_AJobThatWasGoingWhenTheServerStoppedIsInterruptedAndGoesOn(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	dir := filepath.Join(f.root, "nuevo")
	// what a server that died in the copy leaves: the record in `copying`
	rec := record{Job: Job{ID: "abc123abc123", Role: Models, From: filepath.Join(f.install, "models"), To: dir, Mode: Copy, State: StateCopying}}
	m0 := NewManager(f.host)
	m0.recs[Models] = &rec
	m0.save()
	f.m = NewManager(f.host)
	j, _ := f.m.Job(context.Background())
	if j.State != StateInterrupted || !j.CanResume {
		t.Fatalf("interrupted: %+v", j)
	}
	if g := f.m.Gate(); g.Models || g.Projects {
		t.Error("nothing is held by a job that is not running")
	}
	if _, err := f.m.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.m.Wait()
	if f.state() != StateRestartPending {
		t.Fatalf("%s", f.state())
	}
}

func TestManager_RevertBeforeTheRestartPutsTheChoiceBack(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	a, b := filepath.Join(f.root, "a"), filepath.Join(f.root, "b")
	f.change(Models, a, Copy)
	if f.state() != StateRestartPending {
		t.Fatal(f.state())
	}
	if _, err := f.m.Revert(context.Background(), Models); err != nil {
		t.Fatal(err)
	}
	if c, _ := ReadChoice(f.db); c.Models != nil {
		t.Errorf("the choice is as it was: %+v", c)
	}
	if g := f.m.Gate(); g.Models {
		t.Error("the gate is lifted")
	}
	if _, err := f.m.Revert(context.Background(), Models); refusal(t, err).Reason != "nothing_to_revert" {
		t.Error("nothing to revert twice")
	}
	if _, err := os.Stat(filepath.Join(a, "sd", "a.safetensors")); err != nil {
		t.Error("the copy stays where it was made: nothing is deleted")
	}
	// and a change after it is a new one
	if _, err := f.change(Models, b, Copy); err != nil || f.state() != StateRestartPending {
		t.Fatalf("a new change: %v %s", err, f.state())
	}
}

func TestManager_GoingBackWarnsOfWhatWasMadeSinceAndTheLinksFollow(t *testing.T) {
	f := newFixture(t)
	f.models(map[string]string{"a.safetensors": strings.Repeat("a", 4000)})
	a, b := filepath.Join(f.root, "a"), filepath.Join(f.root, "b")
	f.change(Models, a, Copy)
	f.restart()
	f.m.ReconcileAtStart(nil)
	f.change(Models, b, Copy, CodeOldStays)
	f.restart()
	f.m.ReconcileAtStart(nil)
	if got, _ := os.Readlink(filepath.Join(f.install, "models")); got != b {
		t.Fatalf("models leads to the folder that was chosen last: %q", got)
	}
	if f.host.Resolved.Choice.Previous[Models] != a {
		t.Fatalf("the previous one is kept: %+v", f.host.Resolved.Choice)
	}
	// something is made in b after the change and a does not have it
	writeTree(t, b, map[string]string{"nuevo.safetensors": strings.Repeat("n", 3000)})
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: a, Mode: UseThere})
	r := refusal(t, err)
	if r.Status != 422 || len(r.Warnings) != 1 || r.Warnings[0].Code != CodeCreatedSince || r.Warnings[0].Detail.Examples[0] != "nuevo.safetensors" {
		t.Fatalf("going back lists what is not in the previous folder: %+v", r)
	}
	if _, err := f.change(Models, a, UseThere, CodeCreatedSince); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		t.Fatalf("%s", f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	if got, _ := os.Readlink(filepath.Join(f.install, "models")); got != a {
		t.Errorf("back to a: %q", got)
	}
	if read(t, filepath.Join(b, "nuevo.safetensors")) != strings.Repeat("n", 3000) {
		t.Error("what was made in b stays in b: nothing is deleted")
	}
}

// slowFS makes each file take a moment, so that a test can cut the copy half way.
type slowFS struct {
	osFS
	created atomic.Int32
	gate    chan struct{}
}

func (s *slowFS) waitFor(n int32) {
	for s.created.Load() < n {
		time.Sleep(5 * time.Millisecond)
	}
}

func (s *slowFS) release() { s.created.Store(1 << 20) }

type slowFile struct {
	File
	s *slowFS
}

func (f slowFile) Write(b []byte) (int, error) {
	time.Sleep(15 * time.Millisecond)
	return f.File.Write(b)
}

func (s *slowFS) Create(p string, m os.FileMode) (File, error) {
	s.created.Add(1)
	file, err := s.osFS.Create(p, m)
	if err != nil {
		return nil, err
	}
	if s.created.Load() > 1<<19 {
		return file, nil
	}
	return slowFile{file, s}, nil
}
