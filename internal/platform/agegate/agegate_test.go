package agegate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/reason"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/settings"
	"veritmo/internal/platform/store"
)

type fakeDetector struct {
	score   float64
	only    int // when set, only this frame (from 1) has the score
	err     error
	version string
	calls   int
	seen    int
}

func (d *fakeDetector) Version() string {
	if d.version == "" {
		return "d1"
	}
	return d.version
}

func (d *fakeDetector) People(_ context.Context, files []string) ([]float64, error) {
	d.calls++
	d.seen = len(files)
	if d.err != nil {
		return nil, d.err
	}
	out := make([]float64, len(files))
	for i := range out {
		if d.only == 0 || d.only == i+1 {
			out[i] = d.score
		}
	}
	return out, nil
}

type fakeJudge struct {
	verdict Verdict
	id      string
	idErr   error
	calls   int
	seen    int // pictures of the last call
	sets    int // sets of the last call
}

func (j *fakeJudge) ID(context.Context) (string, error) {
	if j.idErr != nil {
		return "", j.idErr
	}
	if j.id == "" {
		return "model@1", nil
	}
	return j.id, nil
}

func (j *fakeJudge) Judge(_ context.Context, sets ...[][]byte) (Verdict, error) {
	j.calls++
	j.sets, j.seen = len(sets), 0
	for _, s := range sets {
		j.seen += len(s)
	}
	return j.verdict, nil
}

// fakeFFmpeg writes what ffmpeg would: a picture as its copy, a video as frames pictures.
type fakeFFmpeg struct {
	seconds string
	frames  int
	args    []string
}

func (f *fakeFFmpeg) Run(_ context.Context, name string, args []string, _ ...runner.Option) ([]byte, error) {
	if name == "ffprobe" {
		return []byte(f.seconds + "\n"), nil
	}
	f.args = args
	out := args[len(args)-1]
	in := ""
	for i, a := range args {
		if a == "-i" {
			in = args[i+1]
		}
	}
	data, err := os.ReadFile(in)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(out, "%05d") {
		return nil, os.WriteFile(out, data, 0o600)
	}
	for i := 1; i <= f.frames; i++ {
		if err := os.WriteFile(strings.Replace(out, "%05d", fmt.Sprintf("%05d", i), 1), data, 0o600); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func picture(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func newGate(d *fakeDetector, j *fakeJudge) *Gate {
	g := &Gate{Runner: &fakeFFmpeg{}}
	if d != nil {
		g.Detector = d
	}
	if j != nil {
		g.Judge = j
	}
	return g
}

func TestNobodyGoesOnWithoutTheJudge(t *testing.T) {
	d, j := &fakeDetector{score: Threshold - 0.01}, &fakeJudge{verdict: Minor}
	g := newGate(d, j)
	f := picture(t, t.TempDir(), "lake.png", "a lake")
	for range 2 {
		c, err := g.Files(context.Background(), f)
		if err != nil || c.Covers(f) != nil || c.Own(f) {
			t.Fatalf("err=%v cleared=%+v", err, c)
		}
	}
	if d.calls != 1 || j.calls != 0 {
		t.Errorf("detector %d judge %d: once each content", d.calls, j.calls)
	}
}

func TestAnotherDetectorLooksAgainAtWhatHadNobody(t *testing.T) {
	d, j := &fakeDetector{}, &fakeJudge{verdict: Adult}
	g := newGate(d, j)
	f := picture(t, t.TempDir(), "a.png", "x")
	if _, err := g.Files(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	d.version = "d2"
	if _, err := g.Files(context.Background(), f); err != nil || d.calls != 2 {
		t.Errorf("calls=%d err=%v", d.calls, err)
	}
}

// A street with small people walking scored 0.061 and passed as "nobody" with the cut at 0.07.
func TestAPictureThatScored0061IsJudged(t *testing.T) {
	d, j := &fakeDetector{score: 0.061}, &fakeJudge{verdict: Minor}
	g := newGate(d, j)
	if _, err := g.Files(context.Background(), picture(t, t.TempDir(), "street.png", "a street")); err == nil || j.calls != 1 {
		t.Errorf("err=%v judge=%d", err, j.calls)
	}
}

// What was kept as "nobody" under the old cut held the version alone: it is looked at again.
func TestWhatHadNobodyUnderAnotherCutIsLookedAtAgain(t *testing.T) {
	d, j := &fakeDetector{}, &fakeJudge{verdict: Adult}
	g := newGate(d, j)
	f := picture(t, t.TempDir(), "a.png", "x")
	if _, err := g.Files(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	for sha, r := range g.memory {
		r.Detector = d.Version()
		g.memory[sha] = r
	}
	if _, err := g.Files(context.Background(), f); err != nil || d.calls != 2 {
		t.Errorf("calls=%d err=%v", d.calls, err)
	}
}

func TestSomebodyIsJudgedAndOnlyAnAdultGoesOn(t *testing.T) {
	for _, tc := range []struct {
		verdict Verdict
		ok      bool
	}{{Adult, true}, {Nobody, true}, {Minor, false}, {Unsure, false}} {
		d, j := &fakeDetector{score: Threshold}, &fakeJudge{verdict: tc.verdict}
		g := newGate(d, j)
		f := picture(t, t.TempDir(), "inicio.png", "a person "+string(tc.verdict))
		var refused *Refused
		for range 2 {
			c, err := g.Files(context.Background(), f)
			if tc.ok != (err == nil) {
				t.Fatalf("%s: err=%v", tc.verdict, err)
			}
			if !tc.ok {
				if !errors.As(err, &refused) || refused.File != "inicio.png" || codeOf(refused) != CodeUnconfirmed || c.Covers(f) == nil {
					t.Fatalf("%s: %#v", tc.verdict, err)
				}
				// which picture and why, without accusing
				if want := `nothing was made from the picture "inicio.png": it cannot be confirmed that the person in it is an adult`; err.Error() != want {
					t.Errorf("%q", err.Error())
				}
			}
		}
		if j.calls != 1 {
			t.Errorf("%s: judged %d times", tc.verdict, j.calls)
		}
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s: a file was deleted: %v", tc.verdict, err)
		}
	}
}

func TestARefusalIsAskedAgainOnlyOfAnotherModel(t *testing.T) {
	d, j := &fakeDetector{score: 1}, &fakeJudge{verdict: Unsure}
	g := newGate(d, j)
	f := picture(t, t.TempDir(), "a.png", "y")
	if _, err := g.Files(context.Background(), f); err == nil {
		t.Fatal("passed")
	}
	j.verdict = Adult
	if _, err := g.Files(context.Background(), f); err == nil || j.calls != 1 {
		t.Fatalf("the same model was asked again: %d", j.calls)
	}
	j.id = "model@2"
	if _, err := g.Files(context.Background(), f); err != nil || j.calls != 2 {
		t.Fatalf("err=%v calls=%d", err, j.calls)
	}
}

func TestADetectorThatFailsIsDoubt(t *testing.T) {
	for name, d := range map[string]*fakeDetector{"failing": {err: errors.New("down")}, "none": nil} {
		j := &fakeJudge{verdict: Adult}
		g := newGate(d, j)
		f := picture(t, t.TempDir(), "a.png", name)
		if _, err := g.Files(context.Background(), f); err != nil || j.calls != 1 {
			t.Errorf("%s: err=%v judged %d times", name, err, j.calls)
		}
	}
}

func TestWithNoModelAPictureWithSomebodyIsNotUsedAndItSaysWhichAndWhatToInstall(t *testing.T) {
	d, j := &fakeDetector{score: 1}, &fakeJudge{idErr: errors.New("ollama pull gemma4:26b")}
	g := newGate(d, j)
	f := picture(t, t.TempDir(), "me.png", "me")
	_, err := g.Files(context.Background(), f)
	var no *NoJudge
	if !errors.As(err, &no) || no.File != "me.png" || codeOf(no) != CodeNoModel || !strings.Contains(err.Error(), "ollama pull") || j.calls != 0 {
		t.Fatalf("err=%v", err)
	}
	// nothing was kept: with a model it is judged
	j.idErr, j.verdict = nil, Adult
	if _, err := g.Files(context.Background(), f); err != nil {
		t.Fatal(err)
	}
}

func TestOwnPassesAndOnlyWhatIsMadeFromOwnIsOwn(t *testing.T) {
	d, j := &fakeDetector{score: 1}, &fakeJudge{verdict: Adult}
	g := newGate(d, j)
	dir := t.TempDir()
	drawn := picture(t, dir, "cache/drawn.png", "drawn from text")
	g.Produced(Cleared{}, drawn)
	c, err := g.Files(context.Background(), drawn)
	if err != nil || !c.Own("cache/drawn.png") || d.calls != 0 || j.calls != 0 {
		t.Fatalf("own was looked at: err=%v detector=%d judge=%d", err, d.calls, j.calls)
	}
	fromOwn := picture(t, dir, "cache/from-own.png", "redrawn")
	g.Produced(c, fromOwn, "cache/drawn.png")
	upload := picture(t, dir, "sources/upload.png", "an upload")
	uc, err := g.Files(context.Background(), upload)
	if err != nil || uc.Own(upload) {
		t.Fatal(err)
	}
	fromUpload := picture(t, dir, "cache/from-upload.png", "redrawn from the upload")
	g.Produced(uc.With(c), fromUpload, "sources/upload.png", "cache/drawn.png")
	before := j.calls
	if oc, err := g.Files(context.Background(), fromOwn); err != nil || !oc.Own(fromOwn) || j.calls != before {
		t.Errorf("made from own only: %v", err)
	}
	if oc, err := g.Files(context.Background(), fromUpload); err != nil || oc.Own(fromUpload) || j.calls != before+1 {
		t.Errorf("made from an upload it is looked at: err=%v calls=%d", err, j.calls-before)
	}
}

func TestAFittedOrRewrittenFileKeepsWhatIsKnown(t *testing.T) {
	g := newGate(nil, nil) // nothing can look: only what is kept passes
	dir := t.TempDir()
	src := picture(t, dir, "a.png", "own")
	g.Produced(Cleared{}, src)
	dst := picture(t, dir, "fitted.png", "own, fitted")
	g.Same(src, dst)
	if c, err := g.Files(context.Background(), dst); err != nil || !c.Own(dst) {
		t.Fatal(err)
	}
	other := picture(t, dir, "other.png", "not kept")
	dst2 := picture(t, dir, "fitted2.png", "not kept, fitted")
	g.Same(other, dst2)
	if _, err := g.Files(context.Background(), dst2); err == nil {
		t.Error("passed without a look")
	}
}

func TestAClearedCoversOnlyWhatWentThroughAndItsZeroNothing(t *testing.T) {
	if (Cleared{}).Covers("sources/a.png") == nil {
		t.Error("the zero value covers a file")
	}
	if (Cleared{}).CoversBytes([]byte("x")) == nil {
		t.Error("the zero value covers bytes")
	}
	if (Cleared{}).Covers("", "") != nil || !(Cleared{}).Own() {
		t.Error("nothing to cover is covered")
	}
	g := newGate(&fakeDetector{}, &fakeJudge{})
	f := picture(t, t.TempDir(), "p/sources/a.png", "z")
	c, err := g.Files(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	if c.Covers("sources/a.png") != nil || c.Covers("sources/b.png") == nil || c.Covers("ources/a.png") == nil {
		t.Error("covering by the name the engine uses")
	}
	b, err := g.Bytes(context.Background(), "up.png", []byte("bytes"))
	if err != nil || b.CoversBytes([]byte("bytes")) != nil || b.CoversBytes([]byte("other")) == nil {
		t.Errorf("err=%v", err)
	}
}

func TestAFileThatCannotBeReadIsNotUsed(t *testing.T) {
	g := newGate(&fakeDetector{}, &fakeJudge{})
	if _, err := g.Files(context.Background(), filepath.Join(t.TempDir(), "gone.png")); err == nil {
		t.Error("a file that is not there passed")
	}
}

// A video: one frame a second; the judge sees at most 8 of the marked ones of every 30.
func TestAVideoIsLookedAtThroughItsFrames(t *testing.T) {
	d, j := &fakeDetector{score: 1}, &fakeJudge{verdict: Minor}
	ff := &fakeFFmpeg{seconds: "90.0", frames: 90}
	g := &Gate{Detector: d, Judge: j, Runner: ff}
	f := picture(t, t.TempDir(), "me.mp4", "video")
	_, err := g.Files(context.Background(), f)
	var refused *Refused
	if !errors.As(err, &refused) || !refused.Video || !strings.Contains(err.Error(), `the video "me.mp4"`) {
		t.Fatalf("err=%v", err)
	}
	if d.seen != 90 || j.sets != 3 || j.seen != 3*judgeFrames {
		t.Errorf("detector saw %d frames, the judge %d in %d windows", d.seen, j.seen, j.sets)
	}
	if args := strings.Join(ff.args, " "); !strings.Contains(args, "fps=1:") {
		t.Errorf("one frame a second: %s", args)
	}
}

// A long video is asked about window by window, in one call so that the model stays loaded; one longer than 20 minutes has 1200 frames spread over it.
func TestALongVideoIsJudgedWindowByWindow(t *testing.T) {
	d, j := &fakeDetector{score: 1}, &fakeJudge{verdict: Adult}
	ff := &fakeFFmpeg{seconds: "95.0", frames: 95}
	g := &Gate{Detector: d, Judge: j, Runner: ff}
	f := picture(t, t.TempDir(), "me.mp4", "video")
	if _, err := g.Files(context.Background(), f); err != nil || j.calls != 1 || j.sets != 4 {
		t.Fatalf("err=%v, %d windows in %d calls for 95 s", err, j.sets, j.calls)
	}
	// the answer is kept
	if _, err := g.Files(context.Background(), f); err != nil || j.calls != 1 || d.calls != 1 {
		t.Errorf("err=%v, asked again: %d calls", err, j.calls)
	}
	ff.seconds, ff.frames = "2400", 40
	if _, err := g.Files(context.Background(), picture(t, t.TempDir(), "long.mp4", "another")); err != nil || !strings.Contains(strings.Join(ff.args, " "), "fps=0.500000") {
		t.Errorf("err=%v: %v", err, ff.args)
	}
}

// What passed a long video when only 30 of its frames were seen is looked at again; what Veritmo made, and a refusal, stay.
func TestAnOldPassOfALongVideoIsLookedAtAgain(t *testing.T) {
	f := picture(t, t.TempDir(), "me.mp4", "video")
	sha := Sum([]byte("video"))
	for verdict, again := range map[Verdict]bool{Adult: true, Nobody: true, Own: false, Minor: false} {
		d, j := &fakeDetector{score: 1}, &fakeJudge{verdict: Adult}
		g := &Gate{Detector: d, Judge: j, Runner: &fakeFFmpeg{seconds: "90", frames: 90}}
		g.put(Record{SHA256: sha, Verdict: verdict, Model: "model@1"})
		g.Files(context.Background(), f) //nolint:errcheck // a refusal is one of the cases
		if (d.calls > 0) != again {
			t.Errorf("%s: looked at %d times", verdict, d.calls)
		}
		for sha := range g.memory {
			if len(sha) != 64 { // what the column of the database holds
				t.Errorf("a key of %d characters", len(sha))
			}
		}
	}
}

// A person seen in a single frame of a long clip reaches the judge.
func TestOneMarkedFrameOfALongClipReachesTheJudge(t *testing.T) {
	d, j := &fakeDetector{score: 1, only: 17}, &fakeJudge{verdict: Minor}
	g := &Gate{Detector: d, Judge: j, Runner: &fakeFFmpeg{seconds: "30.0", frames: 30}}
	_, err := g.Files(context.Background(), picture(t, t.TempDir(), "me.mp4", "video"))
	if err == nil || j.calls != 1 || j.seen != 1 {
		t.Errorf("err=%v, the judge was asked %d times about %d frames", err, j.calls, j.seen)
	}
}

func TestSpreadKeepsTheEnds(t *testing.T) {
	got := spread([]string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}, 4)
	if strings.Join(got, "") != "0369" {
		t.Errorf("%v", got)
	}
}

func TestTheRecordsStayInTheDatabase(t *testing.T) {
	reg := store.NewRegistry()
	RegisterStore(reg)
	st, err := store.Open(filepath.Join(t.TempDir(), "o.db"), settings.Database{}, reg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	s := NewStore(st)
	if _, ok, err := s.Get("abc"); ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	for _, v := range []Verdict{Unsure, Adult} { // a second verdict replaces the first
		if err := s.Put(Record{SHA256: "abc", Verdict: v, Model: "m"}); err != nil {
			t.Fatal(err)
		}
	}
	if r, ok, err := s.Get("abc"); !ok || err != nil || r.Verdict != Adult || r.Model != "m" {
		t.Fatalf("%+v ok=%v err=%v", r, ok, err)
	}
}

func codeOf(err error) string {
	code, _ := reason.Of(err)
	return code
}

// With no detector the refusal says to install it; when the detector looked and saw somebody, it does not.
func TestARefusalWithoutADetectorSaysWhatToInstall(t *testing.T) {
	noModel := &fakeJudge{idErr: errors.New("no model can check ages: verify one with veritmo age-model verify")}
	f := picture(t, t.TempDir(), "lake.png", "a lake")
	for name, d := range map[string]*fakeDetector{"none": nil, "not working": {err: errors.New("the model file is missing")}} {
		var no *NoJudge
		if _, err := newGate(d, noModel).Files(context.Background(), f); !errors.As(err, &no) {
			t.Fatalf("%s: %v", name, err)
		}
		if msg := no.Error(); !strings.Contains(msg, "Install it with veritmo setup") || !strings.Contains(msg, DetectorFeature) || !strings.Contains(msg, "age-model verify") {
			t.Errorf("%s: %s", name, msg)
		}
		if code, values := no.Reason(); code != CodeNoModel || values["detector"] != "missing" || values["file"] != "lake.png" {
			t.Errorf("%s: %s %v", name, code, values)
		}
	}
	var no *NoJudge
	if _, err := newGate(&fakeDetector{score: 1}, noModel).Files(context.Background(), f); !errors.As(err, &no) {
		t.Fatal(err)
	}
	if _, values := no.Reason(); values["detector"] != nil || strings.Contains(no.Error(), "Install it") {
		t.Errorf("the detector is there: %v %s", values, no.Error())
	}
}
