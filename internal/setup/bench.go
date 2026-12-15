package setup

// bench.go: the optional benchmark of `veritmo setup` (openspec add-install-benchmark). The page offers it after an install and from the management screen;
// it runs only when the person starts it, can be cancelled, and leaves its report in the install folder. Nothing is sent anywhere.

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"

	"veritmo/internal/benchmark"
	"veritmo/internal/capability"
)

// benchState is the benchmark of this setup session. The tests are run one by one or all together, and what each measured is kept (the latest good result
// of each test) until they all have one: then the report is saved, and not before.
type benchState struct {
	mu      sync.Mutex
	running bool
	current string
	results []benchmark.Result
	report  *benchmark.Report // the last run, to know if it was cancelled
	cancel  context.CancelFunc
	control *benchmark.Control
	saved   string // where the report of the results that are kept was saved, if it was
}

// BenchAnswer is what GET /setup/api/benchmark gives the page.
type BenchAnswer struct {
	Available bool               `json:"available"` // this setup can run it
	Dir       string             `json:"dir"`
	Tests     []benchmark.Info   `json:"tests"`
	Seconds   int                `json:"estimate_seconds"` // about how long the tests that would run take
	Running   bool               `json:"running"`
	Current   string             `json:"current,omitempty"`
	Results   []benchmark.Result `json:"results"` // the latest of each test, from this session
	Outputs   []string           `json:"outputs"` // what the tests made that is kept, to be seen and deleted
	Missing   []string           `json:"missing"` // the tests that can run here and have no good result yet: the report is exported when none is left
	Complete  bool               `json:"complete"`
	Saved     *benchmark.Report  `json:"saved,omitempty"` // the report on disk
	Cancelled bool               `json:"cancelled,omitempty"`
}

func (s *Server) benchDir(r *http.Request) string {
	if d := r.URL.Query().Get("dir"); d != "" {
		return d
	}
	return s.d.DefaultDir
}

// GET /setup/api/benchmark?dir=
func (s *Server) handleBenchmark(w http.ResponseWriter, r *http.Request) {
	dir := s.benchDir(r)
	a := BenchAnswer{Dir: dir, Tests: []benchmark.Info{}, Results: []benchmark.Result{}}
	if s.d.Bench != nil {
		a.Available = true
		env := s.d.Bench(dir)
		a.Tests = benchmark.Tests(env)
		for _, t := range a.Tests {
			if t.Skip == nil && !t.Optional {
				a.Seconds += t.Estimate
			}
		}
	}
	s.bench.mu.Lock()
	a.Running, a.Current = s.bench.running, s.bench.current
	a.Results = append(a.Results, s.bench.results...)
	if s.bench.report != nil {
		a.Cancelled = s.bench.report.Cancelled
	}
	s.bench.mu.Unlock()
	a.Outputs = benchmark.Outputs(dir)
	a.Missing = benchmark.Missing(a.Tests, a.Results)
	if a.Missing == nil {
		a.Missing = []string{} // a list, not null: the page goes through it
	}
	a.Complete = a.Available && len(a.Missing) == 0 && len(a.Results) > 0
	if a.Complete {
		if rep, ok := benchmark.LoadReport(dir); ok { // only a report of results that are all there is offered
			a.Saved = &rep
		}
	}
	writeJSON(w, http.StatusOK, a)
}

type benchStart struct {
	Dir     string            `json:"dir"`
	Tests   []string          `json:"tests"`   // none: every test that can run
	Engines map[string]string `json:"engines"` // the engine chosen for each test, by test id; none: the default one
}

// POST /setup/api/benchmark/start
func (s *Server) handleBenchmarkStart(w http.ResponseWriter, r *http.Request) {
	if s.d.Bench == nil {
		apiError(w, http.StatusNotImplemented, "the benchmark is not available in this setup")
		return
	}
	var req benchStart
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, http.StatusBadRequest, "the request is not valid JSON: "+err.Error())
		return
	}
	if req.Dir == "" {
		req.Dir = s.d.DefaultDir
	}
	s.mu.Lock()
	installing := s.job.State == "running"
	s.mu.Unlock()
	if installing {
		apiError(w, http.StatusConflict, "an install is running: it would be measured while it works")
		return
	}
	s.bench.mu.Lock()
	if s.bench.running {
		s.bench.mu.Unlock()
		apiError(w, http.StatusConflict, "the benchmark is already running")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	control := &benchmark.Control{}
	s.bench.running, s.bench.current, s.bench.report, s.bench.cancel, s.bench.control = true, "", nil, cancel, control
	s.bench.mu.Unlock()
	env := s.d.Bench(req.Dir)
	env.Engines, env.Control, env.NoSave = req.Engines, control, true
	m := s.d.Detect(r.Context())
	var machine any = m
	if full, err := capability.BuildReport(s.d.Table, m, "auto"); err == nil {
		machine = full // what `veritmo machine --json` prints: the machine, its tier and what each feature does on it
	}
	go func() {
		rep, _ := benchmark.Run(ctx, env, req.Tests, machine, func(e benchmark.Event) {
			s.bench.mu.Lock()
			defer s.bench.mu.Unlock()
			if e.Phase == "start" {
				s.bench.current = e.Test
			} else if e.Result != nil {
				s.bench.results = benchmark.Merge(s.bench.results, *e.Result)
				s.bench.current = ""
			}
		})
		s.bench.mu.Lock()
		kept := append([]benchmark.Result{}, s.bench.results...)
		s.bench.mu.Unlock()
		// the report is saved when every test that can run here has a good result, whichever runs they came from. It is saved BEFORE the run is said to be
		// over: whoever sees it finished (the page, a test) must find the report on disk
		var saved string
		if len(benchmark.Missing(benchmark.Tests(env), kept)) == 0 && len(kept) > 0 {
			rep.Results, rep.Cancelled = kept, false
			if path, err := benchmark.Save(req.Dir, rep); err == nil {
				saved = path
			}
		}
		s.bench.mu.Lock()
		if saved != "" {
			s.bench.saved = saved
		}
		s.bench.running, s.bench.current, s.bench.report, s.bench.cancel, s.bench.control = false, "", &rep, nil, nil
		s.bench.mu.Unlock()
		cancel()
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"running": true})
}

// POST /setup/api/benchmark/cancel {"test": "music"}: ends that test, if it is the one that is running, and the run goes on with the next. Without a test
// it ends the whole run. What was measured is kept.
func (s *Server) handleBenchmarkCancel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Test string `json:"test"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	_ = json.NewDecoder(r.Body).Decode(&req)
	s.bench.mu.Lock()
	cancel, control := s.bench.cancel, s.bench.control
	s.bench.mu.Unlock()
	done := false
	switch {
	case req.Test != "":
		done = control.Stop(req.Test)
	case cancel != nil:
		cancel()
		done = true
	}
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": done})
}

// GET /setup/api/benchmark/file?dir=&name=picture.png: what a test made, to be seen. Only the names the tests write, only from reports/outputs.
func (s *Server) handleBenchmarkFile(w http.ResponseWriter, r *http.Request) {
	p, ok := benchmark.OutputPath(s.benchDir(r), r.URL.Query().Get("name"))
	if !ok {
		apiError(w, http.StatusNotFound, "there is no such file")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	http.ServeFile(w, r, p)
}

// POST /setup/api/benchmark/delete {"dir": "", "test": "picture"}: deletes what that test made and forgets its result; without a test it deletes everything
// the benchmark left (what the tests made and the reports). Not while it runs.
func (s *Server) handleBenchmarkDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir  string `json:"dir"`
		Test string `json:"test"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, http.StatusBadRequest, "the request is not valid JSON: "+err.Error())
		return
	}
	if req.Dir == "" {
		req.Dir = s.d.DefaultDir
	}
	s.bench.mu.Lock()
	defer s.bench.mu.Unlock()
	if s.bench.running {
		apiError(w, http.StatusConflict, "the benchmark is running: stop it first")
		return
	}
	if req.Test == "" {
		if err := benchmark.RemoveAll(req.Dir); err != nil {
			apiError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.bench.results, s.bench.report, s.bench.saved = []benchmark.Result{}, nil, ""
		writeJSON(w, http.StatusOK, map[string]any{"deleted": "all"})
		return
	}
	kept := []benchmark.Result{}
	removed := false
	for _, res := range s.bench.results {
		if res.ID != req.Test {
			kept = append(kept, res)
			continue
		}
		removed = true
		if res.File != "" {
			benchmark.RemoveOutput(req.Dir, res.File)
		}
	}
	for _, ext := range []string{".png", ".mp4", ".mp3"} { // also what an earlier session left
		benchmark.RemoveOutput(req.Dir, req.Test+ext)
	}
	s.bench.results = kept
	writeJSON(w, http.StatusOK, map[string]any{"deleted": req.Test, "had_result": removed})
}
