package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/video/assemble"
)

type gradeFixture struct {
	dir  string
	cfg  *config.Config
	step *gradeStep
	run  *runner.FakeRunner
	buf  *bytes.Buffer
	// looks is what the fake measurement answers for each clip (by file name) at factor 1; a clip that is not there is a graded copy
	looks map[string]assemble.Look
	// measured are the factors the measurements were asked for; measureErr makes the ones under 1 fail
	measured   []float64
	measureErr error
}

func skinPicture(t *testing.T, p string, c color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func newGradeFixture(t *testing.T, grade *config.ColourGrade) *gradeFixture {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for _, p := range []string{"cache/scene_s1.mp4", "cache/scene_s2.mp4"} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("clip "+p), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// the reference: skin with the chroma the real portrait has
	skinPicture(t, "sources/cast-marina.png", color.NRGBA{R: 205, G: 160, B: 135, A: 255})
	cfg := &config.Config{Project: "demo", Output: config.Output{Mode: config.ModeVideo, ColourGrade: grade},
		Scenes: []config.Scene{{ID: "s1", Prompt: "a"}, {ID: "s2", Prompt: "b"}}}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name == "ffmpeg" {
			if out := inv.Args[len(inv.Args)-1]; !strings.HasPrefix(out, "-") {
				_ = os.MkdirAll(filepath.Dir(out), 0o755)
				_ = os.WriteFile(out, []byte("graded"), 0o644)
			}
		}
		return runner.ScriptedResult{}
	})
	buf := &bytes.Buffer{}
	f := &gradeFixture{dir: dir, cfg: cfg, run: fr, buf: buf, looks: map[string]assemble.Look{}}
	f.step = newGradeStep(cfg, events.New(buf, true), fr, dir)
	if f.step != nil {
		f.step.measure = func(_ context.Context, clip string, factor float64) (assemble.Look, error) {
			f.measured = append(f.measured, factor)
			if f.measureErr != nil && factor < 1 {
				return assemble.Look{}, f.measureErr
			}
			if l, ok := f.looks[filepath.Base(clip)]; ok {
				// the skin does not lose its colour in step with the factor: it keeps most of it (chroma follows factor^0.7)
				return assemble.Look{Saturation: l.Saturation * factor, Skin: l.Skin, SkinChroma: l.SkinChroma * math.Pow(factor, 0.7)}, nil
			}
			// the graded copy is less colourful than the clip it was made from
			return assemble.Look{Saturation: 0.6, Skin: 0.1, SkinChroma: 25}, nil
		}
	}
	return f
}

var (
	redSkin = assemble.Look{Saturation: 0.9, Skin: 0.1, SkinChroma: 42}
	// veryRed is a skin that is over the limit even at the lowest factor
	veryRed  = assemble.Look{Saturation: 0.95, Skin: 0.1, SkinChroma: 80}
	niceSkin = assemble.Look{Saturation: 0.5, Skin: 0.2, SkinChroma: 26}
)

func (f *gradeFixture) apply(t *testing.T, i int, clip string) string {
	t.Helper()
	return f.step.apply(context.Background(), f.cfg.Scenes[i], clip)
}

func TestGradeStep_OffUnlessTheProjectAsksForIt(t *testing.T) {
	f := newGradeFixture(t, nil)
	if f.step != nil {
		t.Fatal("a project without output.colour_grade has no step")
	}
	if got := f.step.apply(context.Background(), config.Scene{ID: "s1"}, "cache/scene_s1.mp4"); got != "cache/scene_s1.mp4" {
		t.Errorf("a nil step leaves the clip: %q", got)
	}
	f.step.finish() // nothing to write, and no panic
}

func TestGradeStep_BringsDownTheClipWhoseSkinIsTooColourfulAndLeavesTheOthers(t *testing.T) {
	f := newGradeFixture(t, &config.ColourGrade{Reference: "cast-marina.png"})
	f.looks["scene_s1.mp4"], f.looks["scene_s2.mp4"] = redSkin, niceSkin
	graded := f.apply(t, 0, "cache/scene_s1.mp4")
	if !strings.HasPrefix(graded, "cache/scene_s1.grade.") || !strings.HasSuffix(graded, ".mp4") {
		t.Fatalf("the join must use the graded clip: %q", graded)
	}
	if got := f.apply(t, 1, "cache/scene_s2.mp4"); got != "cache/scene_s2.mp4" {
		t.Errorf("a clip with natural skin is not touched: %q", got)
	}
	var line string
	for _, c := range f.run.Calls() {
		if l := strings.Join(c.Args, " "); strings.Contains(l, "eq=saturation") {
			line = l
		}
	}
	if !strings.Contains(line, "-i cache/scene_s1.mp4") || !strings.Contains(line, "-c:a copy") {
		t.Errorf("one ffmpeg run on that clip: %q", line)
	}
	// reference skin chroma 23.5 (the picture above) x 1.15 = 27.0 over the clip's 42: the guess is 0.643 and, as the chroma falls with factor^0.7, it is
	// checked and lowered to the largest factor that reaches the limit
	if m := regexp.MustCompile(`eq=saturation=(0\.\d+)`).FindStringSubmatch(line); m == nil {
		t.Errorf("the factor is in the filter: %q", line)
	} else if v, _ := strconv.ParseFloat(m[1], 64); v < assemble.MinGradeFactor || v >= 0.643 || 42*math.Pow(v, 0.7) > 27.0*1.03 {
		t.Errorf("the factor %v must be under the first guess and bring the skin to the limit", v)
	}
	if data, err := os.ReadFile(filepath.Join(f.dir, graded)); err != nil || string(data) != "graded" {
		t.Errorf("the graded clip is in the cache: %v %q", err, data)
	}
	if left, _ := filepath.Glob("cache/*.part.mp4"); len(left) != 0 {
		t.Errorf("nothing half-made is left: %v", left)
	}
	f.step.finish()
	var rep GradeReport
	data, err := os.ReadFile(filepath.Join(f.dir, "cache", ColourGradeFile))
	if err != nil || json.Unmarshal(data, &rep) != nil {
		t.Fatalf("the report is written: %v %s", err, data)
	}
	if rep.Reference != "sources/cast-marina.png" || rep.Scenes["s1"].Factor >= 1 || rep.Scenes["s1"].Before.Saturation != 0.9 || rep.Scenes["s1"].After.Saturation != 0.6 || rep.Scenes["s2"].Factor != 1 {
		t.Errorf("the report says what was measured before and after: %+v", rep)
	}
	if !strings.Contains(f.buf.String(), "1 of 2 clips") {
		t.Errorf("the run says how many clips were brought down: %s", f.buf.String())
	}
}

func TestGradeStep_AGradedClipIsReusedAndAnOlderOneIsRemoved(t *testing.T) {
	f := newGradeFixture(t, &config.ColourGrade{Reference: "cast-marina.png"})
	f.looks["scene_s1.mp4"] = redSkin
	first := f.apply(t, 0, "cache/scene_s1.mp4")
	calls := len(f.run.Calls())
	if again := f.apply(t, 0, "cache/scene_s1.mp4"); again != first || len(f.run.Calls()) != calls {
		t.Errorf("the same clip and factor are not graded again: %q %q, %d calls", first, again, len(f.run.Calls())-calls)
	}
	if !strings.Contains(f.buf.String(), `"type":"skipped"`) {
		t.Errorf("the reuse is a skipped event: %s", f.buf.String())
	}
	// another clip for the scene: a new graded one, and the old one goes
	if err := os.WriteFile("cache/scene_s1.mp4", []byte("another clip"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := f.apply(t, 0, "cache/scene_s1.mp4")
	if second == first {
		t.Fatal("a clip that changed is graded again")
	}
	if _, err := os.Stat(first); err == nil {
		t.Errorf("the graded clip of the old one is removed: %s", first)
	}
	if got, _ := filepath.Glob("cache/scene_s1.grade.*.mp4"); len(got) != 1 {
		t.Errorf("one graded clip per scene: %v", got)
	}
}

func TestGradeStep_WithoutAReferenceTheFirstPictureOfTheRunIsIt(t *testing.T) {
	f := newGradeFixture(t, &config.ColourGrade{Reference: "not-there.png"})
	f.looks["scene_s1.mp4"] = redSkin
	if got := f.apply(t, 0, "cache/scene_s1.mp4"); got != "cache/scene_s1.mp4" {
		t.Errorf("without a picture to take the colour from the clip is kept: %q", got)
	}
	if !strings.Contains(f.buf.String(), "colour grade skipped") || !strings.Contains(f.buf.String(), "no reference picture") {
		t.Errorf("the run says why: %s", f.buf.String())
	}
	f2 := newGradeFixture(t, &config.ColourGrade{})
	skinPicture(t, "cache/scene_s1.png", color.NRGBA{R: 205, G: 160, B: 135, A: 255})
	f2.looks["scene_s1.mp4"] = redSkin
	if got := f2.apply(t, 0, "cache/scene_s1.mp4"); !strings.HasPrefix(got, "cache/scene_s1.grade.") {
		t.Errorf("the first picture of the run is the reference: %q", got)
	}
}

func TestGradeStep_AFailureIsAWarningAndTheSceneKeepsItsClip(t *testing.T) {
	f := newGradeFixture(t, &config.ColourGrade{Reference: "cast-marina.png"})
	f.looks["scene_s1.mp4"] = redSkin
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		return runner.ScriptedResult{Err: context.DeadlineExceeded}
	})
	f.step.run = fr
	if got := f.apply(t, 0, "cache/scene_s1.mp4"); got != "cache/scene_s1.mp4" {
		t.Errorf("ffmpeg fails: the scene keeps its clip: %q", got)
	}
	if !strings.Contains(f.buf.String(), "colour grade skipped, the scene keeps its clip") {
		t.Errorf("the run says it: %s", f.buf.String())
	}
}

// The clip the join uses must not be thrown away as a leftover of a scene that is not in the project (it has an id of its own before `.grade.`).
func TestIsLeftover_KnowsTheGradedClips(t *testing.T) {
	ids := map[string]bool{"p001a": true}
	for _, name := range []string{"scene_p001a.grade.0123abcd0123abcd.mp4", "scene_p001a.grade.0123abcd0123abcd.mp4.part.mp4"} {
		if IsLeftover(name, ids) {
			t.Errorf("%s belongs to a scene of the project", name)
		}
	}
	if !IsLeftover("scene_gone.grade.0123abcd0123abcd.mp4", ids) {
		t.Error("a graded clip of a scene that is gone is a leftover")
	}
}

// The guess of the factor is checked on the frames: a clip that is over the limit even at the lowest factor gets that one, and a measurement that fails
// leaves the guess as it is.
func TestGradeStep_TheFactorIsLoweredToTheFloorOrKeptAsGuessedWhenItCannotBeChecked(t *testing.T) {
	f := newGradeFixture(t, &config.ColourGrade{Reference: "cast-marina.png"})
	f.looks["scene_s1.mp4"] = veryRed
	f.apply(t, 0, "cache/scene_s1.mp4")
	f.step.finish()
	var rep GradeReport
	data, _ := os.ReadFile(filepath.Join(f.dir, "cache", ColourGradeFile))
	if err := json.Unmarshal(data, &rep); err != nil || rep.Scenes["s1"].Factor != assemble.MinGradeFactor {
		t.Errorf("over the limit at the floor: the floor is applied: %v %+v", err, rep.Scenes["s1"])
	}
	if len(f.measured) > 5 {
		t.Errorf("at most five measurements of the factor, and the clip as it is: %v", f.measured)
	}

	g := newGradeFixture(t, &config.ColourGrade{Reference: "cast-marina.png"})
	g.looks["scene_s1.mp4"] = redSkin
	g.measureErr = context.DeadlineExceeded
	got := g.apply(t, 0, "cache/scene_s1.mp4")
	var line string
	for _, c := range g.run.Calls() {
		if l := strings.Join(c.Args, " "); strings.Contains(l, "eq=saturation") && strings.Contains(l, ".part.mp4") {
			line = l
		}
	}
	if !strings.HasPrefix(got, "cache/scene_s1.grade.") || !strings.Contains(line, "eq=saturation=0.643") {
		t.Errorf("a measurement that fails leaves the guess (27.0 over 42): %q %q", got, line)
	}
}
