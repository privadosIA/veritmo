package benchmark

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func put(t *testing.T, dir, rel string) {
	t.Helper()
	rel = onWindows(rel)
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// onWindows gives the program of bin/ its .exe on Windows, where that is the name the benchmark looks for (the Chrome folder and the models stay as they are).
func onWindows(rel string) string {
	if filepath.Separator == '\\' && strings.HasPrefix(rel, "bin/") && !strings.Contains(rel[4:], "/") {
		return rel + ".exe"
	}
	return rel
}

// program is the name of a program without its .exe, the same on every system.
func program(name string) string { return strings.TrimSuffix(filepath.Base(name), ".exe") }

// a full install: the engine, the SD 1.5 model, ffmpeg and Chrome
func fullInstall(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"bin/sd", "bin/ffmpeg", "bin/ffprobe", "bin/chrome-for-testing/chrome-mac/Google Chrome for Testing", "models/" + sd15,
		"bin/ace-lm", "bin/ace-synth", "models/music/acestep-5Hz-lm-1.7B-Q8_0.gguf", "models/music/acestep-v15-turbo-Q8_0.gguf"} {
		put(t, dir, f)
	}
	return dir
}

// infoOf is the description of the test with that id.
func infoOf(infos []Info, id string) Info {
	for _, i := range infos {
		if i.ID == id {
			return i
		}
	}
	return Info{}
}

type calls struct {
	mu   sync.Mutex
	list []string
}

func (c *calls) add(s string) { c.mu.Lock(); c.list = append(c.list, s); c.mu.Unlock() }

// fakeRun stands for the programs: sd writes the picture it was asked for, veritmo writes the video; the output says Metal.
func fakeRun(c *calls) func(context.Context, string, []string, string, []string) Execution {
	return func(ctx context.Context, name string, args []string, dir string, env []string) Execution {
		c.add(program(name) + " " + strings.Join(args, " "))
		switch program(name) {
		case "sd":
			for i, a := range args {
				if a == "-o" {
					_ = os.WriteFile(args[i+1], []byte("png"), 0o644)
				}
			}
			return Execution{Seconds: 12.5, PeakRSSMB: 3100, Output: "ggml_metal_device_init: ..."}
		default:
			if strings.Contains(strings.Join(args, " "), "--mode music") {
				_ = os.MkdirAll(filepath.Join(dir, "out", "benchmark"), 0o755)
				_ = os.WriteFile(filepath.Join(dir, "out", "benchmark", "bench.mp3"), []byte("mp3"), 0o644)
				return Execution{Seconds: 72.6, PeakRSSMB: 40, Output: "[2026-12-05T10:59:12Z] compose done   scene=bench (62474ms) artifact=x\n[2026-12-05T11:00:15Z] synth  done   scene=bench (10065ms) artifact=y\n[2026-12-05T11:00:25Z] export done   scene=bench (95ms) artifact=z\n"}
			}
			_ = os.MkdirAll(filepath.Join(dir, "out"), 0o755)
			_ = os.WriteFile(filepath.Join(dir, "out", "benchmark.mp4"), []byte("mp4"), 0o644)
			return Execution{Seconds: 8, PeakRSSMB: 900, Output: "[t] render done   scene=s01 (8048ms) artifact=a\n[t] clip   done   scene=s01 (131ms) artifact=b\n"}
		}
	}
}

func TestTheBenchmarkRunsTheTestsAndKeepsAReport(t *testing.T) {
	dir := fullInstall(t)
	c := &calls{}
	env := Env{Dir: dir, Veritmo: "/opt/veritmo/veritmo", Version: "1.2.3", Run: fakeRun(c)}
	var events []string
	rep, err := Run(context.Background(), env, nil, map[string]string{"os": "darwin"}, func(e Event) { events = append(events, e.Test+":"+e.Phase) })
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 3 || rep.Results[0].Status != StatusOK || rep.Results[1].Status != StatusOK || rep.Results[2].Status != StatusOK {
		t.Fatalf("%+v", rep.Results)
	}
	if rep.Kind != ReportKind || rep.Veritmo != "1.2.3" {
		t.Errorf("the report says what it is and which program made it: %+v", rep)
	}
	if mu := rep.Results[2]; mu.ID != "music" || len(mu.Phases) != 3 || mu.Phases[0].Name != "compose" || mu.Phases[0].Seconds != 62.474 || mu.Phases[1].Name != "synth" {
		t.Errorf("the music test reports compose and synth apart: %+v", mu)
	}
	if mo := rep.Results[1]; len(mo.Phases) != 2 || mo.Phases[0].Name != "render" {
		t.Errorf("and the clip its render and clip: %+v", mo)
	}
	if p := rep.Results[0]; p.ID != "picture" || p.Seconds != 12.5 || p.PeakRSSMB != 3100 || p.Backend != "metal" {
		t.Errorf("what the picture measured: %+v", p)
	}
	if m := rep.Results[1]; m.ID != "motion" || m.Backend != "" || m.Seconds != 8 {
		t.Errorf("motion has no backend to say: %+v", m)
	}
	if strings.Join(events, " ") != "picture:start picture:done motion:start motion:done music:start music:done" {
		t.Errorf("events: %v", events)
	}
	// the same work on every machine: fixed seed, steps and size
	if !strings.Contains(c.list[0], "--steps 10") || !strings.Contains(c.list[0], "--seed 1") || !strings.Contains(c.list[0], "-W 512 -H 512") {
		t.Errorf("the picture is made with fixed parameters: %s", c.list[0])
	}
	if !strings.Contains(c.list[1], "--mode video scenes.yaml") {
		t.Errorf("motion runs the real pipeline: %s", c.list[1])
	}
	if !strings.Contains(c.list[2], "--mode music scenes.yaml") {
		t.Errorf("and so does music: %s", c.list[2])
	}
	got, ok := LoadReport(dir)
	if !ok || len(got.Results) != 3 || !strings.Contains(string(got.Machine), "darwin") {
		t.Errorf("the report is on disk, with the machine: %v %+v", ok, got)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".benchmark-*")); len(left) != 0 {
		t.Errorf("the temporary folder is removed: %v", left)
	}
}

func TestATestWhoseNeedsAreMissingIsSkippedWithTheReason(t *testing.T) {
	dir := fullInstall(t)
	_ = os.Remove(filepath.Join(dir, "models", sd15))
	_ = os.RemoveAll(filepath.Join(dir, "bin", "chrome-for-testing"))
	_ = os.RemoveAll(filepath.Join(dir, "models", "music"))
	env := Env{Dir: dir, Veritmo: "/x/veritmo", Run: fakeRun(&calls{})}
	infos := Tests(env)
	pic, mot, mus := infoOf(infos, "picture"), infoOf(infos, "motion"), infoOf(infos, "music")
	if pic.Skip == nil || !strings.Contains(pic.Skip.EN, "Stable Diffusion 1.5") || mot.Skip == nil || !strings.Contains(mot.Skip.EN, "Chrome") ||
		mus.Skip == nil || !strings.Contains(mus.Skip.EN, "models/music") {
		t.Fatalf("what would be skipped is said before it starts: %+v", infos)
	}
	rep, err := Run(context.Background(), env, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rep.Results {
		if r.Status != StatusSkipped || r.Reason == "" {
			t.Errorf("%+v", r)
		}
	}
}

func TestAProgramThatFailsIsReportedAsFailed(t *testing.T) {
	dir := fullInstall(t)
	env := Env{Dir: dir, Veritmo: "/x/veritmo", Run: func(ctx context.Context, name string, args []string, d string, e []string) Execution {
		return Execution{Seconds: 1, ExitErr: errors.New("exit status 1")}
	}}
	rep, _ := Run(context.Background(), env, []string{"picture"}, nil, nil)
	if len(rep.Results) != 1 || rep.Results[0].Status != StatusFailed || !strings.Contains(rep.Results[0].Reason, "exit status 1") {
		t.Fatalf("%+v", rep.Results)
	}
}

func TestATestThatGoesOverItsTimeIsATimeoutNotAFailureOfTheMachine(t *testing.T) {
	dir := fullInstall(t)
	env := Env{Dir: dir, Veritmo: "/x/veritmo", Timeout: 50 * time.Millisecond, Run: func(ctx context.Context, name string, args []string, d string, e []string) Execution {
		<-ctx.Done()
		return Execution{Seconds: 0.05, ExitErr: ctx.Err()}
	}}
	rep, _ := Run(context.Background(), env, []string{"picture"}, nil, nil)
	if rep.Results[0].Status != StatusTimeout {
		t.Errorf("%+v", rep.Results[0])
	}
	if rep.Cancelled {
		t.Error("a timeout is not the person cancelling")
	}
}

func TestCancellingEndsTheRunningTestAndKeepsWhatWasMeasured(t *testing.T) {
	dir := fullInstall(t)
	ctx, cancel := context.WithCancel(context.Background())
	n := 0
	env := Env{Dir: dir, Veritmo: "/x/veritmo", Run: func(c context.Context, name string, args []string, d string, e []string) Execution {
		n++
		if program(name) == "sd" {
			for i, a := range args {
				if a == "-o" {
					_ = os.WriteFile(args[i+1], []byte("png"), 0o644)
				}
			}
			return Execution{Seconds: 3, Output: "ggml_metal"}
		}
		cancel() // the person cancels during the second test
		<-c.Done()
		return Execution{ExitErr: c.Err()}
	}}
	rep, err := Run(ctx, env, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Cancelled || len(rep.Results) != 2 || rep.Results[0].Status != StatusOK || rep.Results[1].Status != StatusCancelled {
		t.Fatalf("%+v", rep)
	}
	if got, ok := LoadReport(dir); !ok || !got.Cancelled || len(got.Results) != 2 {
		t.Errorf("the report of a cancelled run is kept: %v %+v", ok, got)
	}
}

func TestOnlyTheTestsAskedForRun(t *testing.T) {
	dir := fullInstall(t)
	c := &calls{}
	rep, _ := Run(context.Background(), Env{Dir: dir, Veritmo: "/x/veritmo", Run: fakeRun(c)}, []string{"motion"}, nil, nil)
	if len(rep.Results) != 1 || rep.Results[0].ID != "motion" || len(c.list) != 1 {
		t.Errorf("%+v %v", rep.Results, c.list)
	}
}

func TestBackendOf(t *testing.T) {
	for out, want := range map[string]string{"ggml_metal_device_init": "metal", "ggml_cuda_init: found 1 CUDA devices": "cuda", "ggml_vulkan: Found 1 Vulkan devices": "vulkan", "nothing special": "cpu"} {
		if got := backendOf(out); got != want {
			t.Errorf("%q: %s", out, got)
		}
	}
}

// RealRun measures a real program: its time, and its output to read the backend from.
func TestRealRunMeasuresAProgram(t *testing.T) {
	ex := RealRun(context.Background(), os.Args[0], []string{"-test.run=XXX_nothing"}, t.TempDir(), nil)
	if ex.ExitErr != nil || ex.Seconds <= 0 || !strings.Contains(ex.Output, "PASS") && !strings.Contains(ex.Output, "no tests") {
		t.Errorf("%+v", ex)
	}
	if bad := RealRun(context.Background(), filepath.Join(t.TempDir(), "nope"), nil, "", nil); bad.ExitErr == nil {
		t.Error("a program that does not exist is an error")
	}
}

// the music engine of an install is not always the default one: the models that are there are the ones asked for
func TestTheMusicTestAsksForTheModelsThatAreInstalled(t *testing.T) {
	dir := fullInstall(t)
	c := &calls{}
	if _, err := Run(context.Background(), Env{Dir: dir, Veritmo: "/x/veritmo", Run: fakeRun(c)}, []string{"music"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	lm, synth, ok := musicModels(dir)
	if !ok || lm != "acestep-5Hz-lm-1.7B-Q8_0.gguf" || synth != "acestep-v15-turbo-Q8_0.gguf" {
		t.Errorf("%s %s %v", lm, synth, ok)
	}
	put(t, dir, "models/music/acestep-v15-xl-turbo-Q8_0.gguf")
	if _, synth, _ := musicModels(dir); synth != "acestep-v15-xl-turbo-Q8_0.gguf" {
		t.Errorf("the XL turbo is the default and wins when it is installed: %s", synth)
	}
}

// A report can be sent: the install folder and the home folder are taken out of what it says.
func TestTheReportHoldsNoPathOfThePerson(t *testing.T) {
	dir := fullInstall(t)
	home, _ := os.UserHomeDir()
	env := Env{Dir: dir, Veritmo: "/x/veritmo", Run: func(ctx context.Context, name string, args []string, d string, e []string) Execution {
		return Execution{ExitErr: errors.New("cannot open " + filepath.Join(dir, "models", "x.gguf") + " nor " + filepath.Join(home, "other", "y"))}
	}}
	rep, _ := Run(context.Background(), env, []string{"picture"}, nil, nil)
	r := rep.Results[0].Reason
	if strings.Contains(r, dir) || (home != "" && strings.Contains(r, home)) || !strings.Contains(r, "<install>") {
		t.Errorf("%q", r)
	}
	path, ok := LatestReportPath(dir)
	if !ok || filepath.Base(filepath.Dir(path)) != "reports" {
		t.Fatalf("the report is in reports/: %q", path)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), dir) {
		t.Errorf("the file on disk holds the install folder: %s", raw)
	}
}

func TestPhasesOfAddsUpTheScenesInOrder(t *testing.T) {
	out := "[t] render done   scene=a (1000ms) artifact=x\n[t] clip   done   scene=a (500ms) artifact=y\n[t] render done   scene=b (2000ms) artifact=z\nnot a phase line\n"
	got := phasesOf(out)
	if len(got) != 2 || got[0] != (PhaseTime{"render", 3}) || got[1] != (PhaseTime{"clip", 0.5}) {
		t.Errorf("%+v", got)
	}
}

// A test is measured with the model the person chose among the installed ones, and the report says which: two machines are only comparable with the same one.
func TestAPictureIsMeasuredWithTheModelThatWasChosen(t *testing.T) {
	dir := fullInstall(t)
	infos := Tests(Env{Dir: dir, Veritmo: "/x/veritmo"})
	if len(infos[0].Engines) != 1 || infos[0].Engines[0].ID != "sd15" {
		t.Fatalf("with only SD 1.5 there is nothing to choose: %+v", infos[0].Engines)
	}
	put(t, dir, "models/sd_xl_base_1.0.safetensors")
	infos = Tests(Env{Dir: dir, Veritmo: "/x/veritmo"})
	if len(infos[0].Engines) != 2 || infos[0].Engine != "sd15" || infos[0].Estimate != 60 {
		t.Fatalf("two models, and the default is the one the numbers of other machines are in: %+v", infos[0])
	}
	if got := Tests(Env{Dir: dir, Veritmo: "/x/veritmo", Engines: map[string]string{"picture": "sdxl"}})[0]; got.Engine != "sdxl" || got.Estimate != 240 {
		t.Errorf("the estimate follows the choice: %+v", got)
	}
	c := &calls{}
	rep, err := Run(context.Background(), Env{Dir: dir, Veritmo: "/x/veritmo", Run: fakeRun(c), Engines: map[string]string{"picture": "sdxl"}}, []string{"picture"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.list[0], "sd_xl_base_1.0.safetensors") || !strings.Contains(c.list[0], "-W 1024") {
		t.Errorf("sd runs the model that was chosen, at the size it was made for: %s", c.list[0])
	}
	if rep.Results[0].Engine != "Stable Diffusion XL" {
		t.Errorf("the result says which model measured it: %+v", rep.Results[0])
	}
	// asking for one that is not installed is said, not silently changed to another
	rep, _ = Run(context.Background(), Env{Dir: dir, Veritmo: "/x/veritmo", Run: fakeRun(&calls{}), Engines: map[string]string{"picture": "flux"}}, []string{"picture"}, nil, nil)
	if rep.Results[0].Status != StatusSkipped || !strings.Contains(rep.Results[0].Reason, "flux") {
		t.Errorf("%+v", rep.Results[0])
	}
}

func TestTheSongIsMeasuredWithTheSynthesisModelThatWasChosen(t *testing.T) {
	dir := fullInstall(t)
	put(t, dir, "models/music/acestep-v15-xl-turbo-Q8_0.gguf")
	infos := Tests(Env{Dir: dir, Veritmo: "/x/veritmo"})
	m := infoOf(infos, "music")
	if len(m.Engines) != 2 || m.Engine != "acestep-v15-xl-turbo-Q8_0.gguf" {
		t.Fatalf("the XL turbo is the default of the program: %+v", m)
	}
	var scenes string
	run := func(ctx context.Context, name string, args []string, d string, e []string) Execution {
		b, _ := os.ReadFile(filepath.Join(d, "scenes.yaml"))
		scenes = string(b)
		return fakeRun(&calls{})(ctx, name, args, d, e)
	}
	rep, _ := Run(context.Background(), Env{Dir: dir, Veritmo: "/x/veritmo", Run: run, Engines: map[string]string{"music": "acestep-v15-turbo-Q8_0.gguf"}}, []string{"music"}, nil, nil)
	if !strings.Contains(scenes, "synth_model: acestep-v15-turbo-Q8_0.gguf") || strings.Contains(scenes, "xl-turbo") {
		t.Errorf("the project asks for the model that was chosen, not the default: %s", scenes)
	}
	if rep.Results[0].Status != StatusOK || rep.Results[0].Engine != "ACE-Step turbo-Q8_0" {
		t.Errorf("%+v", rep.Results[0])
	}
}

func TestStoppingOneTestOfARunDoesNotStopTheRest(t *testing.T) {
	dir := fullInstall(t)
	ctl := &Control{}
	started := make(chan struct{})
	var order []string
	run := func(ctx context.Context, name string, args []string, d string, e []string) Execution {
		if strings.HasSuffix(strings.TrimSuffix(name, ".exe"), "sd") {
			order = append(order, "picture")
			close(started)
			<-ctx.Done()
			return Execution{ExitErr: ctx.Err()}
		}
		order = append(order, "other")
		return fakeRun(&calls{})(ctx, name, args, d, e)
	}
	go func() { <-started; ctl.Stop("picture") }()
	rep, err := Run(context.Background(), Env{Dir: dir, Veritmo: "/x/veritmo", Run: run, Control: ctl, NoSave: true}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Cancelled || len(rep.Results) != 3 || rep.Results[0].Status != StatusCancelled || rep.Results[1].Status != StatusOK || rep.Results[2].Status != StatusOK {
		t.Errorf("only the picture is cancelled: %+v", rep.Results)
	}
	if _, ok := LatestReportPath(dir); ok {
		t.Error("NoSave leaves the report to the caller")
	}
	if ctl.Stop("") {
		t.Error("nothing is running now")
	}
}

func TestMergeKeepsTheGoodResultAgainstACancelledRepetition(t *testing.T) {
	good := Result{ID: "motion", Status: StatusOK, Seconds: 8}
	have := Merge(nil, good)
	have = Merge(have, Result{ID: "picture", Status: StatusOK})
	if have[0].ID != "picture" || have[1].ID != "motion" {
		t.Errorf("the order of the tests, not of the runs: %+v", have)
	}
	have = Merge(have, Result{ID: "motion", Status: StatusCancelled})
	if have[1].Status != StatusOK || have[1].Seconds != 8 {
		t.Errorf("a cancelled repetition does not replace a good one: %+v", have)
	}
	have = Merge(have, Result{ID: "motion", Status: StatusOK, Seconds: 7})
	if len(have) != 2 || have[1].Seconds != 7 {
		t.Errorf("a good repetition does: %+v", have)
	}
	failed := Merge([]Result{{ID: "music", Status: StatusFailed}}, Result{ID: "music", Status: StatusOK})
	if len(failed) != 1 || failed[0].Status != StatusOK {
		t.Errorf("a failure is replaced by a good one: %+v", failed)
	}
	if m := Missing([]Info{{ID: "picture"}, {ID: "motion"}, {ID: "music", Skip: &Text{}}}, []Result{{ID: "picture", Status: StatusOK}, {ID: "motion", Status: StatusFailed}}); len(m) != 1 || m[0] != "motion" {
		t.Errorf("what cannot run here is not waited for, and a failure is not a result: %v", m)
	}
}

// What a test made is kept to be seen; only those names are served or deleted, and deleting everything touches nothing but reports/.
func TestWhatTheTestsMakeIsKeptAndOnlyThoseFilesCanBeReachedOrDeleted(t *testing.T) {
	dir := fullInstall(t)
	rep, err := Run(context.Background(), Env{Dir: dir, Veritmo: "/x/veritmo", Run: fakeRun(&calls{})}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"picture": "picture.png", "motion": "motion.mp4", "music": "music.mp3"}
	for _, r := range rep.Results {
		if r.File != want[r.ID] {
			t.Errorf("%s keeps %q, want %q", r.ID, r.File, want[r.ID])
		}
		if _, ok := OutputPath(dir, r.File); !ok {
			t.Errorf("%s is not there", r.File)
		}
	}
	if got := Outputs(dir); len(got) != 3 || got[0] != "motion.mp4" {
		t.Errorf("%v", got)
	}
	for _, bad := range []string{"../benchmark.json", "../../etc/passwd", "reports/outputs/picture.png", "picture.png/../x", "notes.txt", "picture.exe", ""} {
		if _, ok := OutputPath(dir, bad); ok {
			t.Errorf("%q must not be reachable", bad)
		}
		if RemoveOutput(dir, bad) {
			t.Errorf("%q must not be deleted", bad)
		}
	}
	if !RemoveOutput(dir, "picture.png") || len(Outputs(dir)) != 2 {
		t.Error("one output is deleted alone")
	}
	keep := filepath.Join(dir, "models", "keep.txt")
	_ = os.WriteFile(keep, []byte("mine"), 0o644)
	if err := RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ReportDir)); err == nil {
		t.Error("reports/ is gone with everything in it")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("and nothing else of the install is touched")
	}
}

func TestThePictureWithLittleVideoMemoryRunsOnlyWhenAskedAndAddsTheFlagsOfTheMode(t *testing.T) {
	dir := fullInstall(t)
	c := &calls{}
	env := Env{Dir: dir, Veritmo: "/x/veritmo", Run: fakeRun(c)}
	if low := infoOf(Tests(env), "picture-lowvram"); !low.Optional || low.Skip != nil || low.Estimate <= infoOf(Tests(env), "picture").Estimate {
		t.Fatalf("it is optional, can run here and takes longer than the normal one: %+v", low)
	}
	rep, err := Run(context.Background(), env, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rep.Results {
		if r.ID == "picture-lowvram" {
			t.Fatalf("run all leaves it out: %+v", rep.Results)
		}
	}
	for _, line := range c.list {
		if strings.Contains(line, "--offload-to-cpu") {
			t.Fatalf("no flag of the mode in a normal run: %s", line)
		}
	}
	rep, err = Run(context.Background(), env, []string{"picture", "picture-lowvram"}, nil, nil)
	if err != nil || len(rep.Results) != 2 || rep.Results[1].ID != "picture-lowvram" || rep.Results[1].Status != StatusOK {
		t.Fatalf("asked for by name, it runs after the normal one: %+v %v", rep.Results, err)
	}
	last := c.list[len(c.list)-1]
	for _, f := range lowVRAMFlags {
		if !strings.Contains(last, f) {
			t.Errorf("the run of the mode carries %s: %s", f, last)
		}
	}
	if !strings.Contains(last, "-o ") || rep.Results[1].File != "picture-lowvram.png" {
		t.Errorf("it keeps its own picture: %q %q", last, rep.Results[1].File)
	}
}

func TestTheReportDoesNotWaitForTheOptionalTest(t *testing.T) {
	dir := fullInstall(t)
	infos := Tests(Env{Dir: dir, Veritmo: "/x/veritmo"})
	var have []Result
	for _, i := range infos {
		if !i.Optional && i.Skip == nil {
			have = append(have, Result{ID: i.ID, Status: StatusOK})
		}
	}
	if m := Missing(infos, have); len(m) != 0 {
		t.Errorf("the optional test is not missing: %v", m)
	}
	have = Merge(have, Result{ID: "picture-lowvram", Status: StatusOK})
	if have[1].ID != "picture-lowvram" {
		t.Errorf("its result goes right after the picture it repeats: %+v", have)
	}
}
