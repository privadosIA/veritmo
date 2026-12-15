// Package benchmark measures what an install does on its machine: a few small tests with inputs made on the spot (no downloads), each with its time, the
// peak memory of the program that did the work and the backend it used. It is opt-in: nothing here runs unless the person asked for it (see
// openspec/changes/add-install-benchmark), and nothing is sent anywhere: the result is a file and a table.
package benchmark

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Status of a test.
const (
	StatusOK        = "ok"
	StatusSkipped   = "skipped"   // something it needs is not installed: not a failure of the machine
	StatusFailed    = "failed"    // the program ran and failed
	StatusTimeout   = "timeout"   // it went over the time it is given: reported as such, not as a failure of the machine
	StatusCancelled = "cancelled" // the person stopped it
)

// Text is a sentence in the two languages of the page.
type Text struct {
	ES string `json:"es"`
	EN string `json:"en"`
}

// PhaseTime is how long one phase of a pipeline test took (compose and synth for a song, render and clip for a clip).
type PhaseTime struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
}

// Result is what one test measured.
type Result struct {
	ID        string  `json:"id"`
	Title     Text    `json:"title"`
	Status    string  `json:"status"`
	Reason    string  `json:"reason,omitempty"`
	Seconds   float64 `json:"seconds,omitempty"`
	PeakRSSMB int64   `json:"peak_rss_mb,omitempty"`
	// PeakVRAMMB is the video memory the test needed: the most any NVIDIA card grew over what it held when the test started (nvidia-smi, sampled while it
	// ran). Empty where there is no nvidia-smi (a card of another make, the CPU, a Mac).
	PeakVRAMMB int64       `json:"peak_vram_mb,omitempty"`
	Backend    string      `json:"backend,omitempty"`
	File       string      `json:"file,omitempty"`   // what the test made, kept to be seen (picture.png, motion.mp4, music.mp3), in reports/outputs
	Engine     string      `json:"engine,omitempty"` // which model measured it: two reports of two machines are only comparable with the same one
	Phases     []PhaseTime `json:"phases,omitempty"`
}

// ReportKind names what the file is, so that whoever receives one (an issue, a mail) knows it without being told.
const ReportKind = "veritmo-benchmark"

// Report is a file of reports/: the results and the machine they were made on, so that a report says where it comes from and can be sent as it is. Machine is
// the machine report of `veritmo machine --json` (system, processor, memory, cards, tier and what each feature does there). It holds no path, user or
// machine name: the texts of the results are cleaned of the install folder and the home folder.
type Report struct {
	Kind      string          `json:"kind"`
	Version   int             `json:"version"`
	Veritmo   string          `json:"veritmo,omitempty"` // the version of the program that measured
	At        string          `json:"at"`
	Machine   json.RawMessage `json:"machine,omitempty"`
	Results   []Result        `json:"results"`
	Cancelled bool            `json:"cancelled,omitempty"`
}

// ReportDir is the folder of the install where the reports are written, one file per run so that they pile up instead of overwriting each other. The
// uninstaller leaves it: it is what the person made, not what the installer put.
const ReportDir = "reports"

// Info says what a test is before it runs: what the page shows to ask for the person's consent.
type Info struct {
	ID       string `json:"id"`
	Title    Text   `json:"title"`
	What     Text   `json:"what"`
	Estimate int    `json:"estimate_seconds"` // about how long it takes with the engine that is chosen (the default one if none is)
	Skip     *Text  `json:"skip,omitempty"`   // why it would not run here, when something it needs is missing
	// Optional marks a test that is run only when it is asked for by name: "run all" leaves it out and the report does not wait for it. It is for what
	// only some machines need to measure (the picture with little video memory).
	Optional bool `json:"optional,omitempty"`
	// Engines are the ones the test can use with what is installed (the models of the picture, the synthesis model of the song): the person chooses
	// which one to measure. Fewer than two means there is nothing to choose.
	Engines []Engine `json:"engines,omitempty"`
	Engine  string   `json:"engine,omitempty"` // the one that runs: the one asked for, else the default
}

// Engine is a way of doing what a test does that is installed here: its name is what the report says.
type Engine struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Estimate int    `json:"estimate_seconds"`
	Default  bool   `json:"default,omitempty"`
}

// pick chooses the engine of a test: the one the person asked for if it is installed, else the default (the one marked, else the first); ok is false
// when they asked for one that is not there.
func pick(engines []Engine, asked string) (Engine, bool) {
	var def Engine
	for i, e := range engines {
		if e.ID == asked && asked != "" {
			return e, true
		}
		if i == 0 || e.Default {
			def = e
		}
	}
	return def, asked == ""
}

// Execution is what a command did.
type Execution struct {
	Seconds   float64
	PeakRSSMB int64
	// PeakVRAMMB is what the card grew by while it ran (see Result.PeakVRAMMB); 0 when it could not be read.
	PeakVRAMMB int64
	Output     string // what it wrote, to read the backend from
	ExitErr    error
}

// Env is what the tests need: the install folder, the veritmo program (the pipeline tests run it), and the way to run a command, which the tests of this
// package replace.
type Env struct {
	Dir     string
	Veritmo string
	// Version is the version of the program, written in the report.
	Version string
	// Run runs a program with its arguments in a folder, with extra environment, and measures it.
	Run func(ctx context.Context, name string, args []string, dir string, env []string) Execution
	// Timeout is the most a test is given (0: five minutes).
	Timeout time.Duration
	// Engines is the engine the person chose for each test, by test id; a test with none uses its default.
	Engines map[string]string
	// Control, when set, lets the caller stop the test that is running without stopping the ones that follow.
	Control *Control
	// NoSave leaves the report to the caller: a caller that runs the tests one by one puts them together and saves them when they are all done.
	NoSave bool
}

// Control stops one test: the program and what it started end, the test is reported as cancelled and the run goes on with the next one. (Cancelling the
// context of Run stops everything.)
type Control struct {
	mu      sync.Mutex
	id      string
	cancel  context.CancelFunc
	stopped bool
}

func (c *Control) begin(id string, cancel context.CancelFunc) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.id, c.cancel, c.stopped = id, cancel, false
	c.mu.Unlock()
}

func (c *Control) end() (stopped bool) {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	stopped = c.stopped
	c.id, c.cancel, c.stopped = "", nil, false
	return stopped
}

// Stop ends the test that is running if it is id (any when id is empty); it says whether there was one to end.
func (c *Control) Stop(id string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel == nil || (id != "" && id != c.id) {
		return false
	}
	c.stopped = true
	c.cancel()
	return true
}

func (e Env) bin(name string) string { return filepath.Join(e.Dir, "bin", name) }

func exists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// test is one of the tests of the benchmark.
type test struct {
	info func(Env) Info
	run  func(ctx context.Context, env Env, tmp string) Result
}

// Tests lists the tests with what each needs, and, for an install, which ones would be skipped.
func Tests(env Env) []Info {
	var out []Info
	for _, t := range registry {
		out = append(out, t.info(env))
	}
	return out
}

// Event is told to the caller as the benchmark goes: a test starts, a test ends with its result.
type Event struct {
	Test   string  `json:"test"`
	Phase  string  `json:"phase"` // start, done
	Result *Result `json:"result,omitempty"`
}

// Run runs the tests named by ids (all when empty), in order, and writes the report in the install folder when it ends, also if it was cancelled: what was
// measured is kept. machine is the machine report to put in it (nil leaves it out).
func Run(ctx context.Context, env Env, ids []string, machine any, progress func(Event)) (Report, error) {
	if env.Dir == "" {
		return Report{}, errors.New("benchmark: no install folder")
	}
	if env.Timeout <= 0 {
		env.Timeout = 5 * time.Minute
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	rep := Report{Kind: ReportKind, Version: 1, Veritmo: env.Version, At: time.Now().UTC().Format(time.RFC3339), Results: []Result{}}
	if machine != nil {
		if b, err := json.Marshal(machine); err == nil {
			rep.Machine = b
		}
	}
	tmp, err := os.MkdirTemp(env.Dir, ".benchmark-")
	if err != nil {
		return rep, err
	}
	defer os.RemoveAll(tmp)
	emit := func(e Event) {
		if progress != nil {
			progress(e)
		}
	}
	for _, t := range registry {
		info := t.info(env)
		if len(want) > 0 && !want[info.ID] {
			continue
		}
		if len(want) == 0 && info.Optional {
			continue
		}
		if ctx.Err() != nil {
			rep.Cancelled = true
			break
		}
		emit(Event{Test: info.ID, Phase: "start"})
		var res Result
		if info.Skip != nil {
			res = Result{ID: info.ID, Title: info.Title, Status: StatusSkipped, Reason: info.Skip.EN}
		} else {
			tctx, cancel := context.WithTimeout(ctx, env.Timeout)
			env.Control.begin(info.ID, cancel)
			if eng, ok := pick(info.Engines, env.Engines[info.ID]); !ok && len(info.Engines) > 0 {
				res = Result{ID: info.ID, Title: info.Title, Status: StatusSkipped, Reason: "the engine " + env.Engines[info.ID] + " is not installed"}
			} else {
				res = t.run(tctx, env, tmp)
				res.Engine = eng.Name
			}
			stopped := env.Control.end()
			switch {
			case ctx.Err() != nil:
				res.Status, res.Reason = StatusCancelled, "stopped"
				rep.Cancelled = true
			case stopped:
				res.Status, res.Reason = StatusCancelled, "stopped"
			case tctx.Err() != nil && res.Status != StatusOK:
				res.Status, res.Reason = StatusTimeout, "it went over "+env.Timeout.String()
			}
			cancel()
		}
		res.Reason = scrub(res.Reason, env.Dir)
		rep.Results = append(rep.Results, res)
		emit(Event{Test: info.ID, Phase: "done", Result: &res})
		if rep.Cancelled {
			break
		}
	}
	if env.NoSave {
		return rep, nil
	}
	if _, err := writeReport(env.Dir, rep); err != nil {
		return rep, err
	}
	return rep, nil
}

// scrub takes out of a text what says who or where: the install folder becomes <install> and the home folder ~, so that a report can be sent.
func scrub(text, install string) string {
	if install != "" {
		text = strings.ReplaceAll(text, install, "<install>")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && home != string(filepath.Separator) {
		text = strings.ReplaceAll(text, home, "~")
	}
	return text
}

// reportName is the file of a run: veritmo-benchmark-<os>-<arch>-<date and time>.json, which is also what the page offers to download.
func reportName(rep Report) string {
	at, err := time.Parse(time.RFC3339, rep.At)
	if err != nil {
		at = time.Now().UTC()
	}
	return "veritmo-benchmark-" + runtime.GOOS + "-" + runtime.GOARCH + "-" + at.UTC().Format("20060102-150405") + ".json"
}

// Save writes a report in reports/ of the install folder and says where.
func Save(dir string, rep Report) (string, error) { return writeReport(dir, rep) }

func writeReport(dir string, rep Report) (string, error) {
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return "", err
	}
	folder := filepath.Join(dir, ReportDir)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(folder, reportName(rep))
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return "", err
	}
	return path, os.Rename(tmp, path)
}

// LatestReportPath is the newest report of an install folder (the names carry the date, so the last one in order); ok is false when there is none.
func LatestReportPath(dir string) (string, bool) {
	files, _ := filepath.Glob(filepath.Join(dir, ReportDir, "veritmo-benchmark-*.json"))
	if len(files) == 0 {
		return "", false
	}
	sort.Strings(files)
	return files[len(files)-1], true
}

// LoadReport reads the newest report of an install folder; ok is false when there is none.
func LoadReport(dir string) (Report, bool) {
	path, ok := LatestReportPath(dir)
	if !ok {
		return Report{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Report{}, false
	}
	var r Report
	if json.Unmarshal(b, &r) != nil {
		return Report{}, false
	}
	return r, true
}

// Merge puts the result of a test among the ones there are: it takes the place of the earlier one of the same test, unless it is a cancelled or skipped
// run and the earlier one was good (stopping a repetition must not throw away what was measured). The order is the one the tests run in.
func Merge(have []Result, r Result) []Result {
	out := make([]Result, 0, len(have)+1)
	replaced := false
	for _, h := range have {
		if h.ID != r.ID {
			out = append(out, h)
			continue
		}
		replaced = true
		if h.Status == StatusOK && (r.Status == StatusCancelled || r.Status == StatusSkipped) {
			out = append(out, h)
		} else {
			out = append(out, r)
		}
	}
	if !replaced {
		out = append(out, r)
	}
	order := map[string]int{}
	for i, t := range registry {
		order[t.info(Env{}).ID] = i
	}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].ID] < order[out[j].ID] })
	return out
}

// Missing are the tests that can run here and have no good result yet: the report that is exported has one of each.
func Missing(tests []Info, results []Result) []string {
	ok := map[string]bool{}
	for _, r := range results {
		if r.Status == StatusOK {
			ok[r.ID] = true
		}
	}
	var out []string
	for _, t := range tests {
		if t.Skip == nil && !t.Optional && !ok[t.ID] {
			out = append(out, t.ID)
		}
	}
	return out
}

// OutputsDir is where what the tests made is kept, to be seen: one file per test, replaced when the test runs again.
const OutputsDir = "reports/outputs"

// keep copies what a test made to reports/outputs/<id>.<extension> and gives the name; empty when it cannot (the result is still good).
func (e Env) keep(id, src string) string {
	name := id + filepath.Ext(src)
	folder := filepath.Join(e.Dir, filepath.FromSlash(OutputsDir))
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return ""
	}
	in, err := os.Open(src)
	if err != nil {
		return ""
	}
	defer in.Close()
	tmp := filepath.Join(folder, name+".tmp")
	out, err := os.Create(tmp)
	if err != nil {
		return ""
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return ""
	}
	if out.Close() != nil || os.Rename(tmp, filepath.Join(folder, name)) != nil {
		_ = os.Remove(tmp)
		return ""
	}
	return name
}

// OutputPath is the file of an output of an install folder, if the name is one of the ones the tests write (nothing else is served or deleted).
func OutputPath(dir, name string) (string, bool) {
	if filepath.Base(name) != name || !outputName.MatchString(name) {
		return "", false
	}
	p := filepath.Join(dir, filepath.FromSlash(OutputsDir), name)
	st, err := os.Stat(p)
	return p, err == nil && st.Mode().IsRegular()
}

var outputName = regexp.MustCompile(`^(picture|picture-lowvram|motion|music)\.(png|mp4|mp3)$`)

// RemoveOutput deletes what one test made; it says whether there was anything.
func RemoveOutput(dir, name string) bool {
	p, ok := OutputPath(dir, name)
	return ok && os.Remove(p) == nil
}

// RemoveAll deletes everything the benchmark left in the install folder: what the tests made and the reports. It touches nothing else.
func RemoveAll(dir string) error {
	return os.RemoveAll(filepath.Join(dir, ReportDir))
}

// Outputs lists the files the tests made that are in the install folder (picture.png, motion.mp4, music.mp3), in the order of the tests.
func Outputs(dir string) []string {
	entries, _ := os.ReadDir(filepath.Join(dir, filepath.FromSlash(OutputsDir)))
	out := []string{}
	for _, e := range entries {
		if outputName.MatchString(e.Name()) && e.Type().IsRegular() {
			out = append(out, e.Name())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
