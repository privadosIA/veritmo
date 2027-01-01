package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"veritmo/internal/components"
	"veritmo/internal/platform/machine"
)

type fakeEnv struct {
	dir      string
	ran      atomic.Int32
	finished atomic.Int32
	manErr   error
	runErr   error
	free     uint64
	// freeAt gives the free space of a folder of its own (the shared folder of the models, apart from the install folder); the rest have free
	freeAt map[string]uint64
	mach   machine.Machine
	// dashboard says the release the fake program belongs to carries a dashboard
	dashboard bool
	// detected counts the readings of the machine; slow makes the manifest (what the plan waits for) take that long
	detected atomic.Int32
	slow     time.Duration
}

func (f *fakeEnv) deps(t *testing.T) Deps {
	tb := table(t)
	man := manifest(t, 50<<20)
	return Deps{
		Detect: func(context.Context) machine.Machine { f.detected.Add(1); return f.mach },
		FreeDisk: func(p string) (uint64, uint64, error) {
			for k, v := range f.freeAt { // the folder as the check names it: a temp folder on a Mac is also /private/var/...
				if k == p || sameFile(k, p) {
					return v, v * 2, nil
				}
			}
			return f.free, f.free * 2, nil
		},
		Table: tb, Catalog: catalogModels(),
		Manifest: func(context.Context) (components.Manifest, string, error) {
			time.Sleep(f.slow)
			if f.manErr != nil {
				return components.Manifest{}, "", f.manErr
			}
			return man, "components-2026.12.1", nil
		},
		DockerFound: func(context.Context) bool { return false },
		Run: func(ctx context.Context, p Plan, o Options) error {
			f.ran.Add(1)
			for _, it := range p.Items {
				o.Progress(Progress{Item: itemKey(it), Phase: PhaseDone})
			}
			return f.runErr
		},
		Finish: func(context.Context, Plan) (string, error) {
			f.finished.Add(1)
			return "http://127.0.0.1:4666/", nil
		},
		DefaultDir:   f.dir,
		Lang:         "es",
		HasDashboard: f.dashboard,
	}
}

func newTestServer(t *testing.T, f *fakeEnv) (*Server, http.Handler) {
	t.Helper()
	if f.dir == "" {
		f.dir = filepath.Join(t.TempDir(), "veritmo")
	}
	if f.free == 0 {
		f.free = 500 * gb
	}
	if f.mach.OS == "" {
		f.mach = noGPU
	}
	s, err := New(f.deps(t))
	if err != nil {
		t.Fatal(err)
	}
	return s, s.Handler()
}

func call(h http.Handler, s *Server, method, path string, body any, mod ...func(*http.Request)) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	r := httptest.NewRequest(method, path, rd)
	r.Header.Set("X-Setup-Token", s.Token())
	for _, m := range mod {
		m(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("%v in %q", err, w.Body)
	}
}

func TestEveryRequestWithoutTheTokenIsRefused(t *testing.T) {
	s, h := newTestServer(t, &fakeEnv{})
	for _, c := range []struct{ method, path string }{
		{"GET", "/"}, {"GET", "/setup.js"}, {"GET", "/setup/api/machine"}, {"POST", "/setup/api/plan"}, {"POST", "/setup/api/install"},
		{"GET", "/setup/api/progress"}, {"POST", "/setup/api/finish"}, {"POST", "/setup/api/close"}, {"POST", "/setup/api/exit"}, {"POST", "/setup/api/heartbeat"}, {"GET", "/setup/api/manage"}, {"POST", "/setup/api/remove"}, {"GET", "/setup/api/benchmark"}, {"GET", "/setup/api/volumes"}, {"GET", "/setup/api/location"}, {"POST", "/setup/api/browse"}, {"POST", "/setup/api/manage/launcher"}, {"POST", "/setup/api/manage/open"}, {"POST", "/setup/api/manage/dashboard"}, {"POST", "/setup/api/benchmark/start"}, {"POST", "/setup/api/benchmark/cancel"},
	} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader("{}"))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s without the token: %d", c.method, c.path, w.Code)
		}
		r = httptest.NewRequest(c.method, c.path+"?t=wrong", strings.NewReader("{}"))
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s with a wrong token: %d", c.method, c.path, w.Code)
		}
	}
	_ = s
}

func TestTheTokenInTheURLSetsACookieForThePage(t *testing.T) {
	s, h := newTestServer(t, &fakeEnv{})
	r := httptest.NewRequest("GET", "/?t="+s.Token(), nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Veritmo setup") {
		t.Fatalf("the page: %d %s", w.Code, w.Body)
	}
	var cookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("the cookie: %+v", cookie)
	}
	// the page's own requests carry the cookie, not the URL
	r = httptest.NewRequest("GET", "/setup.css", nil)
	r.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Errorf("a file with the cookie: %d", w.Code)
	}
}

func TestRealListenerIsLoopbackOnlyAndChecksHostAndOrigin(t *testing.T) {
	s, _ := newTestServer(t, &fakeEnv{})
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	if !strings.HasPrefix(url, "http://127.0.0.1:") || !strings.Contains(url, "?t="+s.Token()) {
		t.Fatalf("the URL to open: %q", url)
	}
	get := func(host, origin string) int {
		req, _ := http.NewRequest("GET", strings.Replace(url, "/?t=", "/setup/api/machine?t=", 1), nil)
		if host != "" {
			req.Host = host
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := get("", ""); c != http.StatusOK {
		t.Errorf("the right request: %d", c)
	}
	if c := get("evil.example.com", ""); c != http.StatusForbidden {
		t.Errorf("another Host (DNS rebinding): %d", c)
	}
	if c := get("", "http://evil.example.com"); c != http.StatusForbidden {
		t.Errorf("another Origin: %d", c)
	}
}

func TestMachineScreenShowsTheTierAndWritesNothing(t *testing.T) {
	f := &fakeEnv{}
	s, h := newTestServer(t, f)
	w := call(h, s, "GET", "/setup/api/machine", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var a MachineAnswer
	decode(t, w, &a)
	if a.Report.Tier.Level != 1 || !strings.Contains(a.Report.Tier.Name.ES, "Mierder") || a.FreeBytes == 0 || a.Dir != f.dir {
		t.Errorf("a machine without a card is the first tier: %+v", a.Report.Tier)
	}
	if a.Manifest.Source != "components-2026.12.1" || a.Manifest.Error != "" || a.Docker {
		t.Errorf("manifest %+v docker %v", a.Manifest, a.Docker)
	}
	if _, err := os.Stat(f.dir); err == nil {
		t.Error("the first screen must write nothing: the install folder was created")
	}
	if f.ran.Load() != 0 {
		t.Error("nothing runs on the first screen")
	}
}

func TestMachineScreenSaysWhenThereIsNoComponentsRelease(t *testing.T) {
	s, h := newTestServer(t, &fakeEnv{manErr: errors.New("no components release recorded")})
	var a MachineAnswer
	decode(t, call(h, s, "GET", "/setup/api/machine", nil), &a)
	if !strings.Contains(a.Manifest.Error, "no components release") {
		t.Errorf("%+v", a.Manifest)
	}
	// the plan can still be made (to look at), but it cannot be installed
	w := call(h, s, "POST", "/setup/api/plan", Choices{Dir: t.TempDir(), Features: []string{"pictures.sd15"}})
	var p Plan
	decode(t, w, &p)
	if problem(p.Blockers, "no-release") == nil || p.Confirmable() {
		t.Errorf("blockers %+v", p.Blockers)
	}
	w = call(h, s, "POST", "/setup/api/install", Choices{Dir: t.TempDir(), Features: []string{"pictures.sd15"}})
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("install without a release: %d", w.Code)
	}
}

func TestPlanEndpoint(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	s, h := newTestServer(t, f)
	w := call(h, s, "POST", "/setup/api/plan", Choices{Mode: ModeNative, Dir: f.dir, Features: []string{"pictures.sd15"}})
	var p Plan
	decode(t, w, &p)
	if w.Code != 200 || p.Backend != "cuda" || item(p, "sd") == nil || !p.Confirmable() {
		t.Fatalf("%d %+v", w.Code, p.Blockers)
	}
	if _, err := os.Stat(f.dir); err == nil {
		t.Error("asking for a plan writes nothing")
	}
	for _, bad := range []string{"{", `{"mode":"quantum"}`} {
		r := httptest.NewRequest("POST", "/setup/api/plan", strings.NewReader(bad))
		r.Header.Set("X-Setup-Token", s.Token())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%q: %d", bad, w.Code)
		}
	}
}

func TestInstallRefusesAPlanThatDoesNotFit(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, free: 1 * gb}
	s, h := newTestServer(t, f)
	w := call(h, s, "POST", "/setup/api/install", Choices{Dir: f.dir, Features: []string{"pictures.sd15"}})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var e struct{ Plan Plan }
	decode(t, w, &e)
	if problem(e.Plan.Blockers, "no-disk") == nil {
		t.Errorf("says how much is missing: %+v", e.Plan.Blockers)
	}
	if f.ran.Load() != 0 {
		t.Error("nothing runs")
	}
	if w := call(h, s, "POST", "/setup/api/install", Choices{Features: []string{"pictures.sd15"}}); w.Code != http.StatusBadRequest {
		t.Errorf("no folder: %d", w.Code)
	}
}

func waitState(t *testing.T, h http.Handler, s *Server, want string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var p map[string]any
		decode(t, call(h, s, "GET", "/setup/api/progress", nil), &p)
		if p["state"] == want {
			return p
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the install never reached %q", want)
	return nil
}

func TestInstallProgressAndFinish(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	s, h := newTestServer(t, f)
	if w := call(h, s, "POST", "/setup/api/finish", nil); w.Code != http.StatusConflict {
		t.Errorf("finish before the install: %d", w.Code)
	}
	var p map[string]any
	decode(t, call(h, s, "GET", "/setup/api/progress", nil), &p)
	if p["state"] != "idle" {
		t.Errorf("before: %v", p["state"])
	}
	c := Choices{Dir: f.dir, Features: []string{"pictures.sd15", "lyrics.whisper"}}
	w := call(h, s, "POST", "/setup/api/install", c)
	if w.Code != http.StatusAccepted {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	p = waitState(t, h, s, "done")
	items, _ := p["items"].([]any)
	if len(items) < 3 {
		t.Errorf("the items of the plan are listed: %v", items)
	}
	w = call(h, s, "POST", "/setup/api/finish", nil)
	var fin struct{ URL string }
	decode(t, w, &fin)
	if w.Code != 200 || fin.URL != "http://127.0.0.1:4666/" || f.finished.Load() != 1 {
		t.Errorf("finish: %d %s", w.Code, w.Body)
	}
}

func TestInstallFailureIsReportedAndCanBeRetried(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, runErr: errors.New("archive/sd/cuda: the download does not match the hash")}
	s, h := newTestServer(t, f)
	c := Choices{Dir: f.dir, Features: []string{"pictures.sd15"}}
	if w := call(h, s, "POST", "/setup/api/install", c); w.Code != http.StatusAccepted {
		t.Fatalf("%d", w.Code)
	}
	p := waitState(t, h, s, "failed")
	if !strings.Contains(p["error"].(string), "does not match") {
		t.Errorf("says what failed: %v", p["error"])
	}
	if w := call(h, s, "POST", "/setup/api/finish", nil); w.Code != http.StatusConflict {
		t.Errorf("a failed install is not finished: %d", w.Code)
	}
	f.runErr = nil
	if w := call(h, s, "POST", "/setup/api/install", c); w.Code != http.StatusAccepted {
		t.Errorf("retry: %d", w.Code)
	}
	waitState(t, h, s, "done")
}

func TestClosingTheSetupInstallsNothingAndSignalsDone(t *testing.T) {
	f := &fakeEnv{}
	s, h := newTestServer(t, f)
	call(h, s, "GET", "/setup/api/machine", nil)
	w := call(h, s, "POST", "/setup/api/close", nil)
	var a struct{ Installed bool }
	decode(t, w, &a)
	if w.Code != 200 || a.Installed {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	select {
	case <-s.Done():
	case <-time.After(time.Second):
		t.Fatal("Done() is closed when the person closes the setup")
	}
	if _, err := os.Stat(f.dir); err == nil {
		t.Error("closing at the first screen leaves no file")
	}
	if f.ran.Load() != 0 {
		t.Error("nothing was installed")
	}
	call(h, s, "POST", "/setup/api/close", nil) // closing twice is harmless
}

func TestNewRefusesIncompleteDependencies(t *testing.T) {
	if _, err := New(Deps{}); err == nil {
		t.Error("a server without its dependencies")
	}
}

// While the install runs the progress carries what is left to download and, once the speed is believed, how long it takes; when it ends it does not.
func TestProgressCarriesTheEstimateWhileTheInstallRuns(t *testing.T) {
	f := &fakeEnv{dir: filepath.Join(t.TempDir(), "veritmo"), free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	release, started := make(chan struct{}), make(chan struct{})
	deps.Run = func(ctx context.Context, p Plan, o Options) error {
		o.Progress(Progress{Item: itemKey(p.Items[0]), Phase: PhaseDownload, Done: 10 << 20, Total: 50 << 20, Rate: 10 << 20})
		close(started)
		<-release
		for _, it := range p.Items {
			o.Progress(Progress{Item: itemKey(it), Phase: PhaseDone})
		}
		return nil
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
	s.mu.Lock()
	s.job.Started = time.Now().Add(-10 * time.Second) // a run that is 10 s old: its speed is believed
	s.mu.Unlock()

	var out struct {
		State    string
		Estimate Estimate
	}
	decode(t, call(h, s, "GET", "/setup/api/progress", nil), &out)
	if out.State != "running" || out.Estimate.Rate != 10<<20 || out.Estimate.RemainingBytes < 40<<20 || out.Estimate.Seconds <= 0 {
		t.Fatalf("while it runs: %+v", out)
	}

	close(release)
	deadline := time.Now().Add(5 * time.Second)
	var done map[string]any
	for time.Now().Before(deadline) {
		done = map[string]any{}
		decode(t, call(h, s, "GET", "/setup/api/progress", nil), &done)
		if done["state"] == "done" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if done["state"] != "done" {
		t.Fatalf("it did not finish: %v", done)
	}
	if _, has := done["estimate"]; has {
		t.Errorf("a finished install has nothing left to estimate: %v", done["estimate"])
	}
}

func TestToolsEndpointChecksWhatBuildingNeedsAndAsksAgainOnRequest(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	s, h := newTestServer(t, f)
	have := map[string]bool{"git": true}
	var asked struct{ system, backend string }
	s.d.Tools = func(system, backend string) []Tool {
		asked.system, asked.backend = system, backend
		ts := RequiredTools(system, backend)
		for i := range ts {
			ts[i].Found = have[ts[i].ID]
		}
		return ts
	}
	read := func() map[string]bool {
		w := call(h, s, "GET", "/setup/api/tools", nil)
		var a struct {
			System, Backend string
			Tools           []Tool
		}
		decode(t, w, &a)
		if w.Code != 200 || len(a.Tools) == 0 {
			t.Fatalf("%d %+v", w.Code, a)
		}
		got := map[string]bool{}
		for _, tl := range a.Tools {
			got[tl.ID] = tl.Found
		}
		return got
	}
	got := read()
	if asked.backend != "cuda" || !got["git"] || got["cmake"] {
		t.Errorf("asked %+v, found %v", asked, got)
	}
	have["cmake"] = true // the person installs it and presses the button
	if got = read(); !got["cmake"] {
		t.Errorf("the next check sees what was installed: %v", got)
	}
	if w := call(h, s, "GET", "/setup/api/tools", nil, func(r *http.Request) { r.Header.Del("X-Setup-Token") }); w.Code == 200 {
		t.Error("without the token it is refused like every other endpoint")
	}
}

// Cancelling stops the install that runs, leaves the setup open (it does not signal Done) and the state is "cancelled", not a failure; a new install
// can be started right after, and cancelling when nothing runs is harmless.
func TestCancelStopsTheRunningInstallAndKeepsTheSetupOpen(t *testing.T) {
	f := &fakeEnv{dir: filepath.Join(t.TempDir(), "veritmo"), free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	started := make(chan struct{})
	var first atomic.Bool
	deps.Run = func(ctx context.Context, p Plan, o Options) error {
		if first.CompareAndSwap(false, true) {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	var none struct{ Cancelled bool }
	decode(t, call(h, s, "POST", "/setup/api/cancel", nil), &none)
	if none.Cancelled {
		t.Error("nothing runs: nothing is cancelled")
	}
	c := Choices{Dir: f.dir, Features: []string{"pictures.sd15"}}
	if w := call(h, s, "POST", "/setup/api/install", c); w.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", w.Code, w.Body)
	}
	<-started
	var run struct{ State, Dir string }
	decode(t, call(h, s, "GET", "/setup/api/progress", nil), &run)
	if run.State != "running" || run.Dir != f.dir {
		t.Errorf("a page that opens now can see the install and its folder: %+v", run)
	}
	var got struct{ Cancelled bool }
	decode(t, call(h, s, "POST", "/setup/api/cancel", nil), &got)
	if !got.Cancelled {
		t.Error("the running install is cancelled")
	}
	p := waitState(t, h, s, "cancelled")
	if p["error"] != "" {
		t.Errorf("a cancelled install is not a failure: %v", p["error"])
	}
	select {
	case <-s.Done():
		t.Fatal("cancelling does not close the setup")
	default:
	}
	if w := call(h, s, "POST", "/setup/api/install", c); w.Code != http.StatusAccepted {
		t.Errorf("a new install after cancelling: %d", w.Code)
	}
	waitState(t, h, s, "done")
}

// A step that has no figures (a retry after a cut, the check, the unpacking) does not make the item forget its size: the totals do not go back to nothing.
func TestAStepWithoutFiguresKeepsTheSizeOfTheDownload(t *testing.T) {
	f := &fakeEnv{dir: filepath.Join(t.TempDir(), "veritmo"), free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	checking, release := make(chan struct{}), make(chan struct{})
	deps.Run = func(ctx context.Context, p Plan, o Options) error {
		k := itemKey(p.Items[0])
		o.Progress(Progress{Item: k, Phase: PhaseDownload, Step: StepDownload, Done: 40 << 20, Total: 50 << 20})
		o.Progress(Progress{Item: k, Phase: PhaseDownload, Step: StepRetry, Done: 40 << 20, Note: "connection problem"})
		o.Progress(Progress{Item: k, Phase: PhaseUnpack, Step: StepUnpack})
		close(checking)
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
	<-checking
	var out struct {
		Items []Progress
	}
	decode(t, call(h, s, "GET", "/setup/api/progress", nil), &out)
	var got *Progress
	for i := range out.Items {
		if out.Items[i].Step == StepUnpack {
			got = &out.Items[i]
		}
	}
	if got == nil || got.Total != 50<<20 || got.Done != 50<<20 {
		t.Errorf("while it unpacks it still knows its size, all of it in: %+v", got)
	}
	close(release)
	waitState(t, h, s, "done")
}

// The folder of models the person chose on the page reaches the install as a folder that is only read (or, if they asked, one that keeps what is downloaded);
// a folder that is not valid is not used.
func TestTheChosenFolderOfModelsReachesTheInstall(t *testing.T) {
	f := &fakeEnv{dir: filepath.Join(t.TempDir(), "veritmo"), free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	var got Options
	deps.Run = func(ctx context.Context, p Plan, o Options) error { got = o; return nil }
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	models := t.TempDir()
	install := func(c Choices) {
		got = Options{}
		if w := call(h, s, "POST", "/setup/api/install", c); w.Code != http.StatusAccepted {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		waitState(t, h, s, "done")
	}
	base := Choices{Dir: f.dir, Features: []string{"pictures.sd15"}}
	install(base)
	if got.ModelsDir != "" {
		t.Errorf("no folder chosen, none used: %+v", got)
	}
	base.ModelsDir = models
	install(base)
	if got.ModelsDir != models || got.ModelsDirUse != ModelsDirRead {
		t.Errorf("a chosen folder is only read: %q %q", got.ModelsDir, got.ModelsDirUse)
	}
	base.ModelsDirKeep = true
	install(base)
	if got.ModelsDirUse != ModelsDirKeep {
		t.Errorf("asked to keep what is downloaded: %q", got.ModelsDirUse)
	}
	base.ModelsDir = filepath.Join(f.dir, "models") // inside the install: refused, not used
	install(base)
	if got.ModelsDir != "" {
		t.Errorf("a folder inside the install is not used: %q", got.ModelsDir)
	}
}

func TestThePlanChoosesWhatFitsInTheSameAnswerAndTheMachineIsReadOnceForAClick(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	s, h := newTestServer(t, f)
	w := call(h, s, "POST", "/setup/api/plan", Choices{Mode: ModeNative, Dir: f.dir, Seed: true})
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var p Plan
	decode(t, w, &p)
	if len(p.Seeded) == 0 {
		t.Fatal("the answer says what it chose")
	}
	chosen := 0
	for _, ft := range p.Features {
		if ft.Selected {
			chosen++
			if !ft.Essential {
				t.Errorf("only the essentials are chosen at first: %s", ft.ID)
			}
		}
	}
	if chosen != len(p.Seeded) {
		t.Errorf("the plan comes with what was chosen: %d selected, %d seeded", chosen, len(p.Seeded))
	}
	if got := f.detected.Load(); got != 1 {
		t.Errorf("one click, one reading of the machine: %d", got)
	}
	if w.Header().Get("Server-Timing") == "" {
		t.Error("the answer says how long each part took")
	}
	// asking for the machine again reads it again (the person may have installed a driver)
	call(h, s, "GET", "/setup/api/machine", nil)
	if got := f.detected.Load(); got != 2 {
		t.Errorf("the machine screen always reads: %d", got)
	}
}

func sameFile(a, b string) bool {
	x, err1 := filepath.EvalSymlinks(a)
	y, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && x == y
}
