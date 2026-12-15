package pipeline

// colourgrade.go: the colour grade of the clips (output.colour_grade). A generated clip can come out with its reds pushed far past those of the picture it
// started from (a face lit red, orange skin). Once the clip of a scene is made, the colour of its skin is measured on a few frames and compared with the
// reference picture's (the reference of the cast, or the first picture of the run); a clip whose skin is more colourful than that gets one saturation factor for
// the whole clip (`eq=saturation`, see assemble.GradeFactor) and the graded copy is the one the video joins. The kept clip and the cache entry stay the plain
// one, so turning the option off gives it back without redrawing anything. Like lip sync it never makes a run fail: whatever goes wrong is a warning and the
// scene keeps the clip it had. What it measured is left in cache/colour-grade.json.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // the reference may be a jpeg
	_ "image/png"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"sync"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/video/assemble"
)

// ColourGradeFile is where a run leaves what the colour grade measured, in the project's cache/.
const ColourGradeFile = "colour-grade.json"

// gradeVersion changes when the way a clip is graded does, so the graded clips of an older version are made again.
const gradeVersion = "grade1"

// GradeScene is what the grade did to the clip of one scene.
type GradeScene struct {
	// Before and After are the look of the clip as it was and as it is joined (the same when it was not touched).
	Before assemble.Look `json:"before"`
	After  assemble.Look `json:"after"`
	// Factor is the saturation factor applied, 1 when the clip needed none.
	Factor float64 `json:"factor"`
}

// GradeReport is cache/colour-grade.json.
type GradeReport struct {
	// Reference is what the limit was taken from (a file of the sources, or the first picture the run drew) and its look.
	Reference     string                `json:"reference"`
	ReferenceLook assemble.Look         `json:"reference_look"`
	Tolerance     float64               `json:"tolerance"`
	Scenes        map[string]GradeScene `json:"scenes"`
}

type gradeStep struct {
	cfg     *config.Config
	emitter *events.Emitter
	run     runner.CommandRunner
	base    string
	tol     float64
	// measure reads the look of a clip (a path under the project) as it would be with the saturation factor applied (1: as it is); a field so a test
	// answers without ffmpeg.
	measure func(ctx context.Context, clip string, factor float64) (assemble.Look, error)

	mu      sync.Mutex
	refDone bool
	refName string
	ref     assemble.Look
	refErr  error
	scenes  map[string]GradeScene
	graded  int
}

// newGradeStep is the step of a run, nil when the project does not ask for it.
func newGradeStep(cfg *config.Config, emitter *events.Emitter, run runner.CommandRunner, base string) *gradeStep {
	g := cfg.Output.ColourGrade
	if g == nil || cfg.Output.Mode != config.ModeVideo {
		return nil
	}
	s := &gradeStep{cfg: cfg, emitter: emitter, run: run, base: base, tol: g.Tolerance, scenes: map[string]GradeScene{}}
	if s.tol <= 0 {
		s.tol = assemble.DefaultGradeTolerance
	}
	s.measure = s.measureClip
	return s
}

// apply returns the project-relative path of the clip the join uses for a scene: the graded one, or clip itself when the clip needs no grade or it could not be
// made (a warning says why).
func (g *gradeStep) apply(ctx context.Context, scene config.Scene, clip string) string {
	if g == nil || scene.Layer || clip == "" {
		return clip
	}
	out, err := g.do(ctx, scene, clip)
	if err != nil {
		if ctx.Err() == nil {
			g.emitter.Warn(scene.ID, fmt.Sprintf("colour grade skipped, the scene keeps its clip: %v", err))
		}
		return clip
	}
	return out
}

func (g *gradeStep) do(ctx context.Context, scene config.Scene, clip string) (string, error) {
	ref, err := g.reference()
	if err != nil {
		return "", err
	}
	before, err := g.measure(ctx, clip, 1)
	if err != nil {
		return "", err
	}
	factor := assemble.GradeFactor(before, ref, g.tol)
	if factor >= 1 {
		g.record(scene.ID, GradeScene{Before: before, After: before, Factor: 1})
		return clip, nil
	}
	factor = g.refine(ctx, clip, factor, assemble.GradeLimit(ref, g.tol))
	clipSum, err := fileSum(joinDir(g.base, clip))
	if err != nil {
		return "", err
	}
	out := path.Join(cache.Dir, fmt.Sprintf("scene_%s.grade.%s.mp4", scene.ID, sum16(clipSum, fmt.Sprintf("%.3f", factor), gradeVersion)))
	if fi, err := os.Stat(joinDir(g.base, out)); err == nil && fi.Size() > 0 {
		g.emitter.Skipped(scene.ID, "grade")
	} else {
		g.emitter.PhaseStart(scene.ID, "grade")
		tmp := out + ".part.mp4"
		if _, err := g.run.Run(ctx, "ffmpeg", assemble.GradeArgs(clip, factor, tmp)); err != nil {
			_ = os.Remove(joinDir(g.base, tmp))
			return "", fmt.Errorf("cannot change the saturation: %w", err)
		}
		if err := os.Rename(joinDir(g.base, tmp), joinDir(g.base, out)); err != nil {
			return "", err
		}
		// one graded clip per scene is kept: the older ones were for another clip or another factor
		old, _ := filepath.Glob(joinDir(g.base, path.Join(cache.Dir, fmt.Sprintf("scene_%s.grade.*.mp4", scene.ID))))
		for _, o := range old {
			if filepath.Base(o) != filepath.Base(out) {
				_ = os.Remove(o)
			}
		}
		g.emitter.PhaseEnd(scene.ID, "grade", out)
	}
	after, err := g.measure(ctx, out, 1)
	if err != nil {
		after = assemble.Look{} // the clip is made; only the report lacks its second number
	}
	g.record(scene.ID, GradeScene{Before: before, After: after, Factor: factor})
	return out, nil
}

// refine lowers the first guess of the factor until the skin of the clip, measured on its frames as the factor would leave them, is at the limit: the
// chroma does not fall in step with the factor, so the guess is checked, then the floor is tried (a clip that is over the limit even there gets the floor) and
// the largest factor in between that reaches the limit is found by halving. At most five measurements of a few small frames each; a measurement that fails
// leaves the guess as it is.
func (g *gradeStep) refine(ctx context.Context, clip string, guess, limit float64) float64 {
	const slack = 1.03 // a skin 3 % over the limit is at it: the measure is of a few frames
	ok := func(f float64) (bool, bool) {
		l, err := g.measure(ctx, clip, f)
		return err == nil && l.SkinChroma <= limit*slack, err == nil
	}
	if reached, measured := ok(guess); reached || !measured {
		return guess
	}
	lo, hi := assemble.MinGradeFactor, guess // lo is as low as it goes, hi is known to be over the limit
	if reached, measured := ok(lo); !reached || !measured {
		return lo
	}
	for i := 0; i < 3; i++ {
		mid := (lo + hi) / 2
		if reached, measured := ok(mid); reached && measured {
			lo = mid
		} else {
			hi = mid
		}
	}
	return math.Round(lo*1000) / 1000
}

func (g *gradeStep) record(id string, s GradeScene) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.scenes[id] = s
	if s.Factor < 1 {
		g.graded++
	}
}

// reference measures, once per run, the picture the limit is taken from: output.colour_grade.reference when the file is there, else the first picture the run
// drew (the first scene's).
func (g *gradeStep) reference() (assemble.Look, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.refDone {
		return g.ref, g.refErr
	}
	candidates := []string{}
	if r := g.cfg.Output.ColourGrade.Reference; r != "" {
		candidates = append(candidates, path.Join(config.SourcesSubdir, r))
	}
	for _, s := range g.cfg.Scenes {
		if !s.Layer {
			candidates = append(candidates, path.Join(cache.Dir, fmt.Sprintf("scene_%s.png", s.ID)))
		}
	}
	for _, c := range candidates {
		img, err := readPicture(joinDir(g.base, c))
		if err != nil {
			continue
		}
		g.refName, g.ref = c, assemble.MeasureLook([]image.Image{img})
		g.refDone = true
		return g.ref, nil
	}
	// a failed attempt is not repeated for every scene: the pictures a later scene finds are not the reference of the others
	g.refErr = errors.New("there is no reference picture to take the skin colour from (output.colour_grade.reference is not in the sources and no picture was drawn yet)")
	g.refDone = true
	return assemble.Look{}, g.refErr
}

func readPicture(p string) (image.Image, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

// measureClip reads a few frames of the clip (two a second, small), with the saturation factor applied when it is under 1, and measures them.
func (g *gradeStep) measureClip(ctx context.Context, clip string, factor float64) (assemble.Look, error) {
	dir, err := os.MkdirTemp(joinDir(g.base, cache.Dir), "grade-frames-")
	if err != nil {
		return assemble.Look{}, err
	}
	defer os.RemoveAll(dir)
	// ffmpeg runs with the project's directory as its working directory, so it is given project-relative paths
	filter := "fps=2,scale=192:-1"
	if factor < 1 {
		filter = assemble.SaturationFilter(factor) + "," + filter
	}
	if _, err := g.run.Run(ctx, "ffmpeg", []string{"-y", "-v", "error", "-i", clip, "-an", "-vf", filter, path.Join(cache.Dir, filepath.Base(dir), "f%03d.png")}); err != nil {
		return assemble.Look{}, fmt.Errorf("cannot read the frames of the clip: %w", err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "f*.png"))
	sort.Strings(files)
	var frames []image.Image
	for _, f := range files {
		if img, err := readPicture(f); err == nil {
			frames = append(frames, img)
		}
	}
	if len(frames) == 0 {
		return assemble.Look{}, errors.New("the clip has no frames to measure")
	}
	return assemble.MeasureLook(frames), nil
}

// finish writes cache/colour-grade.json and says once how many clips were brought down.
func (g *gradeStep) finish() {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.scenes) == 0 {
		return
	}
	data, err := json.MarshalIndent(GradeReport{Reference: g.refName, ReferenceLook: g.ref, Tolerance: g.tol, Scenes: g.scenes}, "", " ")
	if err == nil {
		err = os.WriteFile(joinDir(g.base, path.Join(cache.Dir, ColourGradeFile)), data, 0o644)
	}
	if err != nil {
		g.emitter.Warn("_global", fmt.Sprintf("colour grade: cannot write %s: %v", ColourGradeFile, err))
	}
	g.emitter.Warn("_global", fmt.Sprintf("colour grade: the skin of %d of %d clips was more colourful than the reference's (%.0f %% over it was allowed) and their saturation was brought down; what was measured is in cache/%s", g.graded, len(g.scenes), (g.tol-1)*100, ColourGradeFile))
}
