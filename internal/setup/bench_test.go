package setup

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"veritmo/internal/benchmark"
)

// a server whose benchmark runs fake programs: sd writes the picture it is asked for, anything else the video
func benchServer(t *testing.T, run func(ctx context.Context, name string, args []string, dir string, env []string) benchmark.Execution) (*Server, http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"bin/sd", "bin/ffmpeg", "bin/ffprobe", "bin/chrome-for-testing/chrome", "models/v1-5-pruned-emaonly.safetensors"} {
		if filepath.Separator == '\\' && strings.HasPrefix(f, "bin/") && !strings.Contains(f[4:], "/") {
			f += ".exe" // on Windows the programs are .exe
		}
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakeEnv{dir: dir, free: 500 * gb, mach: noGPU}
	deps := f.deps(t)
	deps.Bench = func(d string) benchmark.Env { return benchmark.Env{Dir: d, Veritmo: "/x/veritmo", Run: run} }
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	return s, s.Handler(), dir
}

func quickRun(calls *atomic.Int32) func(context.Context, string, []string, string, []string) benchmark.Execution {
	return func(ctx context.Context, name string, args []string, dir string, env []string) benchmark.Execution {
		calls.Add(1)
		for i, a := range args {
			if a == "-o" {
				_ = os.WriteFile(args[i+1], []byte("png"), 0o644)
			}
		}
		_ = os.MkdirAll(filepath.Join(dir, "out"), 0o755)
		_ = os.WriteFile(filepath.Join(dir, "out", "benchmark.mp4"), []byte("mp4"), 0o644)
		return benchmark.Execution{Seconds: 2, Output: "ggml_metal"}
	}
}

func waitBench(t *testing.T, h http.Handler, s *Server, want func(BenchAnswer) bool) BenchAnswer {
	t.Helper()
	var a BenchAnswer
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		a = BenchAnswer{}
		decode(t, call(h, s, "GET", "/setup/api/benchmark", nil), &a)
		if want(a) {
			return a
		}
	}
	t.Fatalf("the benchmark did not get there: %+v", a)
	return a
}

// Opt-in: reading what it would do, as often as the page likes, runs nothing and writes nothing.
func TestTheBenchmarkRunsNothingUntilItIsStarted(t *testing.T) {
	var calls atomic.Int32
	s, h, dir := benchServer(t, quickRun(&calls))
	var a BenchAnswer
	for i := 0; i < 3; i++ {
		a = BenchAnswer{}
		decode(t, call(h, s, "GET", "/setup/api/benchmark", nil), &a)
	}
	if !a.Available || len(a.Tests) != 4 || a.Seconds != 90 || a.Running || len(a.Results) != 0 { // music is listed but skipped here (its models are not in this folder), and the optional picture with little video memory is listed but not counted
		t.Fatalf("what it would do: %+v", a)
	}
	if calls.Load() != 0 {
		t.Error("a program ran without the person starting the benchmark")
	}
	if _, ok := benchmark.LatestReportPath(dir); ok {
		t.Error("and nothing was written")
	}
}

func TestTheBenchmarkRunsWhenStartedAndKeepsItsReport(t *testing.T) {
	var calls atomic.Int32
	s, h, dir := benchServer(t, quickRun(&calls))
	if w := call(h, s, "POST", "/setup/api/benchmark/start", benchStart{}); w.Code != http.StatusAccepted {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	a := waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running && len(a.Results) == 3 })
	if a.Results[0].Status != benchmark.StatusOK || a.Results[0].Backend != "metal" || a.Results[2].Status != benchmark.StatusSkipped || a.Saved == nil || len(a.Saved.Results) != 3 {
		t.Fatalf("%+v", a)
	}
	if _, ok := benchmark.LatestReportPath(dir); !ok {
		t.Error("the report is in the install folder")
	}
	if calls.Load() != 2 {
		t.Errorf("two programs ran: %d", calls.Load())
	}
}

func TestCancellingTheBenchmarkEndsTheTestThatRunsAndKeepsWhatWasMeasured(t *testing.T) {
	started := make(chan struct{})
	first := true
	run := func(ctx context.Context, name string, args []string, dir string, env []string) benchmark.Execution {
		if first {
			first = false
			for i, a := range args {
				if a == "-o" {
					_ = os.WriteFile(args[i+1], []byte("png"), 0o644)
				}
			}
			return benchmark.Execution{Seconds: 1, Output: "ggml_metal"}
		}
		close(started)
		<-ctx.Done()
		return benchmark.Execution{ExitErr: ctx.Err()}
	}
	s, h, _ := benchServer(t, run)
	call(h, s, "POST", "/setup/api/benchmark/start", benchStart{})
	<-started
	if w := call(h, s, "POST", "/setup/api/benchmark/start", benchStart{}); w.Code != http.StatusConflict {
		t.Errorf("a second benchmark at once: %d", w.Code)
	}
	call(h, s, "POST", "/setup/api/benchmark/cancel", nil)
	a := waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running && len(a.Results) == 2 })
	if !a.Cancelled || a.Results[0].Status != benchmark.StatusOK || a.Results[1].Status != benchmark.StatusCancelled {
		t.Errorf("%+v", a)
	}
}

func TestTheBenchmarkIsRefusedWhileAnInstallRuns(t *testing.T) {
	var calls atomic.Int32
	s, h, _ := benchServer(t, quickRun(&calls))
	s.mu.Lock()
	s.job.State = "running"
	s.mu.Unlock()
	if w := call(h, s, "POST", "/setup/api/benchmark/start", benchStart{}); w.Code != http.StatusConflict || calls.Load() != 0 {
		t.Errorf("%d: it would measure the install", w.Code)
	}
}

func TestASetupWithoutABenchmarkSaysSo(t *testing.T) {
	s, h := newTestServer(t, &fakeEnv{})
	var a BenchAnswer
	decode(t, call(h, s, "GET", "/setup/api/benchmark", nil), &a)
	if a.Available {
		t.Errorf("%+v", a)
	}
	if w := call(h, s, "POST", "/setup/api/benchmark/start", benchStart{}); w.Code != http.StatusNotImplemented {
		t.Errorf("%d", w.Code)
	}
}

// Nothing is sent anywhere: every request the page makes goes to this machine's own API (a relative address), and it opens no connection of another kind.
func TestThePageOnlyTalksToItsOwnLocalAPI(t *testing.T) {
	js, err := webFS.ReadFile("web/setup.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	// api() is where the page asks its server; the only other request is the one that waits for the helper of a removal that stops that server, which asks an
	// address of this same origin (see waitForHelper)
	if n := strings.Count(src, "fetch("); n != 2 {
		t.Errorf("the page has two places that make requests (api() and the wait for the helper), and %d are here", n)
	}
	if !strings.Contains(src, "fetch(path, { cache: 'no-store' })") || !strings.Contains(src, "path.startsWith('/') && !path.startsWith('//')") && !strings.Contains(src, "!path.startsWith('/') || path.startsWith('//')") {
		t.Error("the wait for the helper asks only an address of this origin")
	}
	if !strings.Contains(src, "fetch('/setup/api/' + path") {
		t.Error("and it goes to /setup/api/ on this origin")
	}
	for _, banned := range []string{"XMLHttpRequest", "WebSocket", "sendBeacon", "EventSource", "new Image(", "importScripts"} {
		if strings.Contains(src, banned) {
			t.Errorf("the page must not use %s: it could send something out", banned)
		}
	}
}

// The tests run one by one, what each measured is kept, and the report is saved when every test that can run here has a good result, not before.
func TestTheTestsRunOneByOneAndTheReportWaitsForOneOfEach(t *testing.T) {
	var calls atomic.Int32
	s, h, dir := benchServer(t, quickRun(&calls))
	call(h, s, "POST", "/setup/api/benchmark/start", benchStart{Tests: []string{"picture"}})
	a := waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running && len(a.Results) == 1 })
	if a.Complete || len(a.Missing) != 1 || a.Missing[0] != "motion" || a.Saved != nil {
		t.Fatalf("one test is not enough to export: %+v", a)
	}
	if _, ok := benchmark.LatestReportPath(dir); ok {
		t.Error("nothing is written until there is one of each")
	}
	call(h, s, "POST", "/setup/api/benchmark/start", benchStart{Tests: []string{"motion"}})
	a = waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running && a.Complete })
	if len(a.Results) != 2 || a.Results[0].ID != "picture" || a.Results[1].ID != "motion" || a.Saved == nil || len(a.Saved.Results) != 2 {
		t.Errorf("both runs are in the report, in the order of the tests: %+v", a)
	}
	if _, ok := benchmark.LatestReportPath(dir); !ok {
		t.Error("now it is saved")
	}
	if calls.Load() != 2 {
		t.Errorf("each test ran once: %d", calls.Load())
	}
}

// Stopping one test does not stop the run: the next one goes on. It is the test that is asked for that stops, not any other.
func TestStoppingOneTestLetsTheRunGoOnWithTheNext(t *testing.T) {
	started := make(chan struct{})
	run := func(ctx context.Context, name string, args []string, dir string, env []string) benchmark.Execution {
		if strings.HasSuffix(strings.TrimSuffix(name, ".exe"), "sd") { // the picture: waits to be stopped
			close(started)
			<-ctx.Done()
			return benchmark.Execution{ExitErr: ctx.Err()}
		}
		_ = os.MkdirAll(filepath.Join(dir, "out"), 0o755)
		_ = os.WriteFile(filepath.Join(dir, "out", "benchmark.mp4"), []byte("mp4"), 0o644)
		return benchmark.Execution{Seconds: 1}
	}
	s, h, dir := benchServer(t, run)
	call(h, s, "POST", "/setup/api/benchmark/start", benchStart{})
	<-started
	var c struct {
		Cancelled bool `json:"cancelled"`
	}
	decode(t, call(h, s, "POST", "/setup/api/benchmark/cancel", map[string]string{"test": "motion"}), &c)
	if c.Cancelled {
		t.Error("asking to stop a test that is not the one running stops nothing")
	}
	decode(t, call(h, s, "POST", "/setup/api/benchmark/cancel", map[string]string{"test": "picture"}), &c)
	if !c.Cancelled {
		t.Fatal("the picture is the one that runs")
	}
	a := waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running && len(a.Results) >= 2 })
	if a.Results[0].Status != benchmark.StatusCancelled || a.Results[1].ID != "motion" || a.Results[1].Status != benchmark.StatusOK {
		t.Errorf("the picture is cancelled and the clip ran: %+v", a.Results)
	}
	if a.Cancelled {
		t.Error("the run was not cancelled, only a test")
	}
	if a.Complete || len(a.Missing) != 1 || a.Missing[0] != "picture" {
		t.Errorf("the picture is still missing: %+v", a)
	}
	if _, ok := benchmark.LatestReportPath(dir); ok {
		t.Error("it is not saved without one of each")
	}
}

// Stopping the repetition of a test does not throw away what it had measured.
func TestStoppingARepetitionKeepsTheGoodResult(t *testing.T) {
	var calls atomic.Int32
	hold := make(chan struct{})
	var blocking atomic.Bool
	started := make(chan struct{}, 1)
	quick := quickRun(&calls)
	run := func(ctx context.Context, name string, args []string, dir string, env []string) benchmark.Execution {
		if blocking.Load() && strings.HasSuffix(strings.TrimSuffix(name, ".exe"), "sd") {
			started <- struct{}{}
			select {
			case <-ctx.Done():
				return benchmark.Execution{ExitErr: ctx.Err()}
			case <-hold:
			}
		}
		return quick(ctx, name, args, dir, env)
	}
	s, h, _ := benchServer(t, run)
	call(h, s, "POST", "/setup/api/benchmark/start", benchStart{})
	waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running && a.Complete })
	blocking.Store(true)
	call(h, s, "POST", "/setup/api/benchmark/start", benchStart{Tests: []string{"picture"}})
	<-started
	call(h, s, "POST", "/setup/api/benchmark/cancel", map[string]string{"test": "picture"})
	a := waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running })
	if !a.Complete || a.Results[0].ID != "picture" || a.Results[0].Status != benchmark.StatusOK {
		t.Errorf("the first measurement is still there: %+v", a.Results)
	}
}

// What the page goes through is a list, never null: Go writes an empty list as null and the page broke on it when the last test was done.
func TestTheAnswerOfTheBenchmarkHasListsNotNull(t *testing.T) {
	var calls atomic.Int32
	s, h, _ := benchServer(t, quickRun(&calls))
	call(h, s, "POST", "/setup/api/benchmark/start", benchStart{})
	waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running && a.Complete })
	body := call(h, s, "GET", "/setup/api/benchmark", nil).Body.String()
	for _, f := range []string{`"missing":null`, `"results":null`, `"tests":null`} {
		if strings.Contains(body, f) {
			t.Errorf("%s in %s", f, body)
		}
	}
}

func TestTheOutputsOfTheTestsCanBeSeenAndDeletedOneByOneOrAllTogether(t *testing.T) {
	var calls atomic.Int32
	s, h, dir := benchServer(t, quickRun(&calls))
	call(h, s, "POST", "/setup/api/benchmark/start", benchStart{})
	a := waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running && a.Complete })
	if len(a.Outputs) != 2 || a.Results[0].File != "picture.png" {
		t.Fatalf("what the tests made is listed: %+v", a.Outputs)
	}
	w := call(h, s, "GET", "/setup/api/benchmark/file?name=picture.png", nil)
	if w.Code != 200 || w.Body.String() != "png" || w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("the picture is served as it is, sandboxed: %d %q %v", w.Code, w.Body, w.Header())
	}
	for _, bad := range []string{"../../etc/passwd", "..%2Fbenchmark.json", "setup-state.json", "picture.png%2F..%2Fx"} {
		if w := call(h, s, "GET", "/setup/api/benchmark/file?name="+bad, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	// one by one: the picture goes, with its result; the clip stays
	if w := call(h, s, "POST", "/setup/api/benchmark/delete", map[string]string{"test": "picture"}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	a = waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running })
	for _, r := range a.Results {
		if r.ID == "picture" {
			t.Errorf("the result of the picture is forgotten: %+v", r)
		}
	}
	if len(a.Outputs) != 1 || a.Outputs[0] != "motion.mp4" || a.Complete || len(a.Missing) != 1 || a.Missing[0] != "picture" {
		t.Errorf("only the picture is gone and it is missing again: %+v", a)
	}
	// all: the outputs and the reports
	if _, ok := benchmark.LatestReportPath(dir); !ok {
		t.Fatal("there was a report")
	}
	if w := call(h, s, "POST", "/setup/api/benchmark/delete", map[string]string{}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	a = waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running })
	if len(a.Outputs) != 0 || len(a.Results) != 0 || a.Saved != nil {
		t.Errorf("nothing is left: %+v", a)
	}
	if _, ok := benchmark.LatestReportPath(dir); ok {
		t.Error("the reports are deleted too")
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", sdName())); err != nil {
		t.Error("and the install is untouched")
	}
}

func TestNothingIsDeletedWhileTheBenchmarkRuns(t *testing.T) {
	started := make(chan struct{})
	run := func(ctx context.Context, name string, args []string, dir string, env []string) benchmark.Execution {
		close(started)
		<-ctx.Done()
		return benchmark.Execution{ExitErr: ctx.Err()}
	}
	s, h, _ := benchServer(t, run)
	call(h, s, "POST", "/setup/api/benchmark/start", benchStart{Tests: []string{"picture"}})
	<-started
	if w := call(h, s, "POST", "/setup/api/benchmark/delete", map[string]string{}); w.Code != http.StatusConflict {
		t.Errorf("%d", w.Code)
	}
	call(h, s, "POST", "/setup/api/benchmark/cancel", nil)
	waitBench(t, h, s, func(a BenchAnswer) bool { return !a.Running })
}

// sdName is the file of the picture engine in bin/: sd.exe on Windows.
func sdName() string {
	if filepath.Separator == '\\' {
		return "sd.exe"
	}
	return "sd"
}
