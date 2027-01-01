package pipeline

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/video/lipsync"
)

// fakeLipsync is the service: it records the jobs and writes the file it is asked for, or fails as it is told.
type fakeLipsync struct {
	ready  bool
	why    string
	errs   []error // one per call, the rest succeed
	jobs   [][3]string
	frames int
	// untouched is the reason the service gives for leaving the clip as it is (the face is too small or goes away): the job answers it with a copy of the input
	untouched string
}

func (f *fakeLipsync) Ready(context.Context) (bool, string) { return f.ready, f.why }
func (f *fakeLipsync) Lipsync(_ context.Context, video, audio, out string, _ agegate.Cleared) (lipsync.Result, error) {
	f.jobs = append(f.jobs, [3]string{video, audio, out})
	if len(f.errs) >= len(f.jobs) && f.errs[len(f.jobs)-1] != nil {
		return lipsync.Result{}, f.errs[len(f.jobs)-1]
	}
	if err := os.WriteFile(out, []byte("synced"), 0o644); err != nil {
		return lipsync.Result{}, err
	}
	if f.untouched != "" {
		return lipsync.Result{Out: out, Frames: 75, Untouched: true, Reason: f.untouched}, nil
	}
	return lipsync.Result{Out: out, Frames: 75, FramesWithoutFace: f.frames}, nil
}

// lipsyncFixture is a project directory with a clip, a soundtrack, the shots of the song, the demucs weights and a fake runner that writes the files the
// programs it stands for would write.
type lipsyncFixture struct {
	dir  string
	cfg  *config.Config
	step *lipsyncStep
	svc  *fakeLipsync
	run  *runner.FakeRunner
	buf  *bytes.Buffer
}

func newLipsyncFixture(t *testing.T, withDemucs bool, svc *fakeLipsync) *lipsyncFixture {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for p, body := range map[string]string{"cache/scene_s1.mp4": "clip", "sources/song.mp3": "song",
		"sources/shots.json": `[{"scene":"s1","piece":2,"start":12.5,"end":15.5,"singer":true}]`} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if withDemucs {
		if err := os.MkdirAll("models/demucs", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("models/demucs/ggml-model-htdemucs-4s-f16.bin", []byte("w"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	silence := 3.0
	cfg := &config.Config{Project: "demo", BGM: &config.BGM{File: "song.mp3", SongMaster: true},
		Scenes: []config.Scene{{ID: "s1", SilenceSeconds: &silence, Lipsync: true}}}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		switch inv.Name {
		case "ffmpeg":
			if out := inv.Args[len(inv.Args)-1]; !strings.HasPrefix(out, "-") {
				_ = os.MkdirAll(filepath.Dir(out), 0o755)
				_ = os.WriteFile(out, []byte("ffmpeg"), 0o644)
			}
		case "demucs":
			stems := inv.Args[2]
			_ = os.MkdirAll(stems, 0o755)
			_ = os.WriteFile(filepath.Join(stems, "target_3_vocals.wav"), []byte("voice"), 0o644)
			_ = os.WriteFile(filepath.Join(stems, "target_0_drums.wav"), []byte("drums"), 0o644)
		}
		return runner.ScriptedResult{}
	})
	buf := &bytes.Buffer{}
	ctx := context.Background()
	if svc != nil { // a nil *fakeLipsync in the interface would not be "no service"
		ctx = WithLipsync(ctx, svc)
	}
	return &lipsyncFixture{dir: dir, cfg: cfg, svc: svc, run: fr, buf: buf,
		step: newLipsyncStep(ctx, cfg, events.New(buf, true), fr, dir)}
}

func (f *lipsyncFixture) apply(t *testing.T) string {
	t.Helper()
	return f.step.apply(context.Background(), 0, f.cfg.Scenes[0], "cache/scene_s1.mp4", 3)
}

func (f *lipsyncFixture) calls(name string) int {
	n := 0
	for _, c := range f.run.Calls() {
		if c.Name == name {
			n++
		}
	}
	return n
}

func TestLipsyncStep_ReSyncsTheClipWithTheVoiceOfTheScenesPlaceInTheSong(t *testing.T) {
	svc := &fakeLipsync{ready: true}
	f := newLipsyncFixture(t, true, svc)
	got := f.apply(t)
	if !strings.HasPrefix(got, "cache/scene_s1.lipsync.") || !strings.HasSuffix(got, ".mp4") {
		t.Fatalf("the join must use the re-synced clip: %q", got)
	}
	if len(svc.jobs) != 1 || !filepath.IsAbs(svc.jobs[0][0]) || !strings.HasSuffix(svc.jobs[0][0], "cache/scene_s1.mp4") || !strings.HasSuffix(svc.jobs[0][1], "scene_s1.lipsync.wav") {
		t.Errorf("job = %v", svc.jobs)
	}
	var slice string
	for _, c := range f.run.Calls() {
		if line := strings.Join(c.Args, " "); c.Name == "ffmpeg" && strings.Contains(line, "-ar 16000") {
			slice = line
		}
	}
	if !strings.Contains(slice, "-ss 12.500 -t 3.000") {
		t.Errorf("the voice of the scene is cut where the shot is in the song: %q", slice)
	}
	if f.calls("demucs") != 1 {
		t.Errorf("demucs runs once: %d", f.calls("demucs"))
	}
	if _, err := os.Stat(f.step.vocals2abs(t)); err != nil {
		t.Errorf("the vocal stem is kept in the cache: %v", err)
	}
	if !strings.Contains(f.buf.String(), lipsync.Warning) {
		t.Errorf("the scene must carry the warning:\n%s", f.buf.String())
	}
}

func (l *lipsyncStep) vocals2abs(t *testing.T) string {
	t.Helper()
	return filepath.Join(l.base, l.vocals)
}

func TestLipsyncStep_ASecondRunDoesNotCallTheServiceAgain(t *testing.T) {
	svc := &fakeLipsync{ready: true}
	f := newLipsyncFixture(t, true, svc)
	first := f.apply(t)
	again := newLipsyncStep(WithLipsync(context.Background(), svc), f.cfg, events.New(f.buf, true), f.run, f.dir) // a new run
	second := again.apply(context.Background(), 0, f.cfg.Scenes[0], "cache/scene_s1.mp4", 3)
	if first != second || len(svc.jobs) != 1 || f.calls("demucs") != 1 {
		t.Errorf("first %q second %q jobs %d demucs %d", first, second, len(svc.jobs), f.calls("demucs"))
	}
	if !strings.Contains(f.buf.String(), `"type":"skipped","scene_id":"s1","phase":"lipsync"`) {
		t.Errorf("the second run says the step was skipped:\n%s", f.buf.String())
	}
}

func TestLipsyncStep_AClipAlreadyReSyncedIsUsedWithoutTheServiceRunning(t *testing.T) {
	svc := &fakeLipsync{ready: true}
	f := newLipsyncFixture(t, true, svc)
	first := f.apply(t)
	for _, down := range []Lipsyncer{&fakeLipsync{ready: false, why: "the service is not running"}, nil} { // a new run with the service stopped, or not set up
		ctx := WithLipsync(context.Background(), down)
		again := newLipsyncStep(ctx, f.cfg, events.New(f.buf, true), f.run, f.dir)
		if got := again.apply(context.Background(), 0, f.cfg.Scenes[0], "cache/scene_s1.mp4", 3); got != first {
			t.Errorf("the re-synced clip is kept: got %q, want %q\n%s", got, first, f.buf.String())
		}
	}
	if strings.Contains(f.buf.String(), "lip sync skipped") {
		t.Errorf("no warning that the step was skipped:\n%s", f.buf.String())
	}
	// and a changed clip does need it: with the service down the scene keeps its clip and says why
	if err := os.WriteFile(filepath.Join(f.dir, "cache/scene_s1.mp4"), []byte("another clip"), 0o644); err != nil {
		t.Fatal(err)
	}
	down := newLipsyncStep(WithLipsync(context.Background(), &fakeLipsync{ready: false, why: "the service is not running"}), f.cfg, events.New(f.buf, true), f.run, f.dir)
	if got := down.apply(context.Background(), 0, f.cfg.Scenes[0], "cache/scene_s1.mp4", 3); got != "cache/scene_s1.mp4" || !strings.Contains(f.buf.String(), "the service is not running") {
		t.Errorf("a changed clip with the service down keeps its clip and says why: got %q\n%s", got, f.buf.String())
	}
}

func TestLipsyncStep_AChangedClipIsReSyncedAndTheOldOneRemoved(t *testing.T) {
	svc := &fakeLipsync{ready: true}
	f := newLipsyncFixture(t, true, svc)
	first := f.apply(t)
	if err := os.WriteFile(filepath.Join(f.dir, "cache/scene_s1.mp4"), []byte("another clip"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := f.apply(t)
	if first == second || len(svc.jobs) != 2 {
		t.Errorf("first %q second %q jobs %d", first, second, len(svc.jobs))
	}
	if _, err := os.Stat(filepath.Join(f.dir, first)); !os.IsNotExist(err) {
		t.Errorf("the re-synced clip of the old clip is not kept: %v", err)
	}
}

func TestLipsyncStep_EveryFailureKeepsTheClipAndSaysWhy(t *testing.T) {
	for name, tc := range map[string]struct {
		svc    *fakeLipsync
		demucs bool
		want   string
	}{
		"stopped":   {&fakeLipsync{ready: false, why: "the lip-sync service is not running: start it from the Environment screen"}, true, "not running"},
		"no models": {&fakeLipsync{ready: false, why: "the model file unet.fp16.onnx is missing from models/musetalk"}, true, "unet.fp16.onnx"},
		"no demucs": {&fakeLipsync{ready: true}, false, "voice separator is not installed"},
		"no face":   {&fakeLipsync{ready: true, errs: []error{lipsync.ErrNoFace}}, true, "cannot be lip-synced"},
		"failed":    {&fakeLipsync{ready: true, errs: []error{errors.New("the musetalk service answered 500: boom")}}, true, "boom"},
		"too small": {&fakeLipsync{ready: true, untouched: "the face is under 100 px tall in most of the frames (0 of 75 are taller; the usual one is 62 px): too small to redraw"}, true, "too small to redraw"},
		"face lost": {&fakeLipsync{ready: true, untouched: "the face is not found for 20 frames in a row (frames 6-25), more than the 12 that follow the last face"}, true, "20 frames in a row"},
	} {
		f := newLipsyncFixture(t, tc.demucs, tc.svc)
		if got := f.apply(t); got != "cache/scene_s1.mp4" {
			t.Errorf("%s: the scene must keep its clip, got %q", name, got)
		}
		out := f.buf.String()
		if !strings.Contains(out, "the scene keeps its clip") || !strings.Contains(out, tc.want) {
			t.Errorf("%s: the warning must say why (%q):\n%s", name, tc.want, out)
		}
	}
}

func TestLipsyncStep_NoServiceInTheBuildKeepsTheClipAndSaysSo(t *testing.T) {
	f := newLipsyncFixture(t, true, nil)
	if f.step == nil {
		t.Fatal("a scene asks for it: the step exists even without a service")
	}
	if got := f.apply(t); got != "cache/scene_s1.mp4" || !strings.Contains(f.buf.String(), "not set up") {
		t.Errorf("got %q:\n%s", got, f.buf.String())
	}
}

func TestLipsyncStep_ABusyServiceIsAskedAgainOnce(t *testing.T) {
	lipsyncBusyWait = 0
	t.Cleanup(func() { lipsyncBusyWait = 10_000_000_000 })
	svc := &fakeLipsync{ready: true, errs: []error{lipsync.ErrBusy}}
	f := newLipsyncFixture(t, true, svc)
	if got := f.apply(t); !strings.Contains(got, ".lipsync.") || len(svc.jobs) != 2 {
		t.Errorf("got %q jobs %d", got, len(svc.jobs))
	}
}

func TestLipsyncStep_OffWhenNoSceneAsksForIt(t *testing.T) {
	svc := &fakeLipsync{ready: true}
	f := newLipsyncFixture(t, true, svc)
	f.cfg.Scenes[0].Lipsync = false
	if step := newLipsyncStep(WithLipsync(context.Background(), svc), f.cfg, events.New(f.buf, true), f.run, f.dir); step != nil {
		t.Fatal("without a scene that asks for it there is no step")
	}
	var none *lipsyncStep
	if got := none.apply(context.Background(), 0, f.cfg.Scenes[0], "cache/scene_s1.mp4", 3); got != "cache/scene_s1.mp4" {
		t.Errorf("got %q", got)
	}
	if got := f.step.apply(context.Background(), 0, f.cfg.Scenes[0], "cache/scene_s1.mp4", 3); got != "cache/scene_s1.mp4" || len(svc.jobs) != 0 || f.buf.Len() != 0 {
		t.Errorf("a scene that does not ask is untouched: %q jobs %d %q", got, len(svc.jobs), f.buf.String())
	}
}

func TestLipsyncStep_ASceneByHandIsPlacedBySilenceSeconds(t *testing.T) {
	svc := &fakeLipsync{ready: true}
	f := newLipsyncFixture(t, true, svc)
	if err := os.Remove(filepath.Join(f.dir, "sources/shots.json")); err != nil {
		t.Fatal(err)
	}
	four, three := 4.0, 3.0
	f.cfg.Scenes = []config.Scene{{ID: "s0", SilenceSeconds: &four}, {ID: "s1", SilenceSeconds: &three, Lipsync: true}}
	f.step.shotsDone = false
	if got := f.step.apply(context.Background(), 1, f.cfg.Scenes[1], "cache/scene_s1.mp4", 3); !strings.Contains(got, ".lipsync.") {
		t.Fatalf("got %q:\n%s", got, f.buf.String())
	}
	var slice string
	for _, c := range f.run.Calls() {
		if line := strings.Join(c.Args, " "); c.Name == "ffmpeg" && strings.Contains(line, "-ar 16000") {
			slice = line
		}
	}
	if !strings.Contains(slice, "-ss 4.000 -t 3.000") {
		t.Errorf("the scene starts where the one before ends: %q", slice)
	}
	// a narrated scene before it makes the place unknown
	f.cfg.Scenes[0].SilenceSeconds = nil
	f.step.shotsDone = false
	if got := f.step.apply(context.Background(), 1, f.cfg.Scenes[1], "cache/scene_s1.mp4", 3); got != "cache/scene_s1.mp4" || !strings.Contains(f.buf.String(), "no place in the song") {
		t.Errorf("got %q:\n%s", got, f.buf.String())
	}
}

// A scene of a run that asks for lip sync is joined with its re-synced clip, while the clip the run keeps (out/clips) and the cache's entry stay the plain one.
func TestLipsync_TheVideoJoinsTheReSyncedClipAndTheKeptClipStaysPlain(t *testing.T) {
	clipSetup(t)
	for p, body := range map[string]string{"sources/song.mp3": "song", "sources/shots.json": `[{"scene":"a","piece":1,"start":2,"end":3.5,"singer":true}]`} {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll("models/demucs", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("models/demucs/ggml-model-htdemucs-4s-f16.bin", []byte("w"), 0o644); err != nil {
		t.Fatal(err)
	}
	scene := silentClipScene("a")
	scene.Lipsync = true
	cfg := &config.Config{
		Project:  "demo",
		Output:   config.Output{File: "out/demo.mp4"},
		Defaults: config.Defaults{Model: "m.safetensors", Voice: "v.onnx", Resolution: "1280x720", Sampler: "euler", Steps: 30, FPS: 30},
		BGM:      &config.BGM{File: "song.mp3", SongMaster: true},
		Scenes:   []config.Scene{scene},
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		switch inv.Name {
		case "ffprobe":
			return runner.ScriptedResult{Stdout: []byte(`{"format":{"duration":"3.0"}}`)}
		case "ffmpeg":
			if out := inv.Args[len(inv.Args)-1]; !strings.HasPrefix(out, "-") {
				_ = os.MkdirAll(filepath.Dir(out), 0o755)
				_ = os.WriteFile(out, []byte("ffmpeg "+out), 0o644)
			}
		case "demucs":
			_ = os.MkdirAll(inv.Args[2], 0o755)
			_ = os.WriteFile(filepath.Join(inv.Args[2], "target_3_vocals.wav"), []byte("voice"), 0o644)
		}
		return runner.ScriptedResult{}
	})
	svc := &fakeLipsync{ready: true}
	var buf bytes.Buffer
	if _, err := runVideo(WithLipsync(context.Background(), svc), cfg, events.New(&buf, true), fr, ttsRunnerAdapter{r: fr}, assembleRunnerAdapter{r: fr},
		&cache.Manifest{Scenes: map[string]cache.SceneEntry{}}, cache.NewOnlyFilter(""), false, nil, "tmp", "", nil, nil); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	if len(svc.jobs) != 1 {
		t.Fatalf("the service was asked %d times:\n%s", len(svc.jobs), buf.String())
	}
	list, err := os.ReadFile("tmp/concat_list.txt")
	if err != nil || !strings.Contains(string(list), "scene_a.lipsync.") || strings.Contains(string(list), "scene_a.mp4") {
		t.Errorf("the join list must name the re-synced clip: %q %v", list, err)
	}
	kept, err := os.ReadFile("out/clips/a.mp4")
	if err != nil || strings.Contains(string(kept), "lipsync") {
		t.Errorf("the kept clip is the plain one: %q %v", kept, err)
	}
	for _, phase := range []string{`"phase":"vocals"`, `"phase":"lipsync"`} {
		if !strings.Contains(buf.String(), phase) {
			t.Errorf("the run reports %s:\n%s", phase, buf.String())
		}
	}
}
