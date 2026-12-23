package describe

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/platform/runner"
)

func TestPlanBlocksCutsAtShotChangesNeverUnderTwoSeconds(t *testing.T) {
	// A cut at 1 s leaves a block of 1 s that joins the next; a cut at 10 and one at 10.8 leave 0.8 s that joins the previous.
	got, merged := PlanBlocks([]float64{1, 6, 10, 10.8}, 20)
	if merged {
		t.Error("nothing was merged for the cap")
	}
	for i, b := range got {
		if b.End-b.Start < MinBlockSeconds {
			t.Errorf("block %d is shorter than %v s: %+v", i, MinBlockSeconds, b)
		}
		if i > 0 && b.Start != got[i-1].End {
			t.Errorf("block %d leaves a gap: %+v after %+v", i, b, got[i-1])
		}
	}
	if got[0].Start != 0 || got[len(got)-1].End != 20 {
		t.Errorf("the blocks do not cover the video: %+v", got)
	}
}

func TestPlanBlocksVideoWithNoCutIsCutEverySevenAndAHalfSeconds(t *testing.T) {
	got, _ := PlanBlocks(nil, 30)
	if len(got) != 4 {
		t.Fatalf("30 s with no cut is 4 blocks, got %+v", got)
	}
	if got[0].End != 7.5 || got[3].End != 30 {
		t.Errorf("blocks = %+v", got)
	}
	if one, _ := PlanBlocks(nil, 5); len(one) != 1 || one[0].End != 5 {
		t.Errorf("a short video is one block: %+v", one)
	}
}

func TestPlanBlocksCapsAtSixteenAndSaysSo(t *testing.T) {
	var cuts []float64
	for s := 3.0; s < 60; s += 3 {
		cuts = append(cuts, s)
	}
	got, merged := PlanBlocks(cuts, 60)
	if len(got) > MaxBlocks || !merged {
		t.Fatalf("20 shots are at most 16 blocks and a warning: %d blocks, merged=%v", len(got), merged)
	}
	assertBlocks(t, got, 60)
	long, merged := PlanBlocks(nil, 120)
	if len(long) != 16 || merged {
		t.Errorf("120 s with no cut are 16 pieces: %d, merged=%v", len(long), merged)
	}
	// Shots that cannot be joined within the length of a block: the cuts are given up for equal pieces.
	cuts = cuts[:0]
	for s := 5.0; s < 120; s += 5 {
		cuts = append(cuts, s)
	}
	got, merged = PlanBlocks(cuts, 120)
	if len(got) != 16 || !merged {
		t.Errorf("24 shots of 5 s are 16 equal pieces: %d, merged=%v", len(got), merged)
	}
	assertBlocks(t, got, 120)
}

func TestPlanBlocksCutsALongShotAlsoWhenTheVideoHasCuts(t *testing.T) {
	// The owner's test: a take of 70 s with one cut at 64 s was two blocks.
	got, merged := PlanBlocks([]float64{64}, 70)
	if len(got) != 10 || merged || got[8].End != 64 {
		t.Fatalf("64 s are nine pieces and the rest one: %d %+v", len(got), got)
	}
	assertBlocks(t, got, 70)
}

func assertBlocks(t *testing.T, got []ShotRange, dur float64) {
	t.Helper()
	if got[0].Start != 0 || got[len(got)-1].End != dur {
		t.Errorf("the blocks do not cover the video: %+v", got)
	}
	for i, b := range got {
		if b.End-b.Start > MaxBlockSeconds+1e-6 {
			t.Errorf("block %d is longer than %v s: %+v", i, MaxBlockSeconds, b)
		}
		if i > 0 && b.Start != got[i-1].End {
			t.Errorf("block %d leaves a gap: %+v after %+v", i, b, got[i-1])
		}
	}
}

func TestFrameTimesAreTheSecondsOfTheLines(t *testing.T) {
	b := ShotRange{Start: 7.5, End: 15}
	lines := []assist.HeardLine{{Start: 2, End: 3}, {Start: 9, End: 9.4}, {Start: 12, End: 16}}
	got := frameTimes(b, lines)
	if len(got) != 3 || got[1] != 9.2 && got[0] != 9.2 || !slices.Contains(got, 13.0) || !slices.IsSorted(got) {
		t.Errorf("frames = %v", got)
	}
	many := []assist.HeardLine{{Start: 8, End: 8.2}, {Start: 9, End: 9.2}, {Start: 10, End: 10.2}, {Start: 11, End: 11.2}, {Start: 14, End: 14.2}}
	if got := frameTimes(b, many); !slices.Equal(got, []float64{8.1, 10.1, 14.1}) {
		t.Errorf("five lines give the first, middle and last: %v", got)
	}
}

func TestFrameTimesAreInsideTheBlock(t *testing.T) {
	for _, b := range []ShotRange{{0, 2}, {10, 12.5}, {4, 60}} {
		ts := frameTimes(b, nil)
		if len(ts) != FramesPerBlock {
			t.Fatalf("frames = %v", ts)
		}
		for i, s := range ts {
			if s < b.Start || s >= b.End {
				t.Errorf("frame %d of %+v at %v is outside it", i, b, s)
			}
			if i > 0 && s <= ts[i-1] {
				t.Errorf("frames of %+v are not in time order: %v", b, ts)
			}
		}
	}
}

// ffmpegVideo makes a clip of 3 s red, 3 s blue (a cut at 3 s), with a 440 Hz tone.
func ffmpegVideo(t *testing.T, dir string, seconds int) string {
	t.Helper()
	needFFmpeg(t)
	out := filepath.Join(dir, "v.mp4")
	args := []string{"-y", "-v", "error",
		"-f", "lavfi", "-i", "color=c=red:s=320x240:r=10:d=3", "-f", "lavfi", "-i", "color=c=blue:s=320x240:r=10:d=3",
		"-filter_complex", "[0][1]concat=n=2:v=1:a=0,format=yuv420p[v]", "-map", "[v]", "-t", "6", out}
	if seconds != 6 {
		args = []string{"-y", "-v", "error", "-f", "lavfi", "-i", "color=c=green:s=320x240:r=10", "-t", strconv.Itoa(seconds), "-pix_fmt", "yuv420p", out}
	}
	if b, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, b)
	}
	return out
}

func TestPlanVideoFindsTheCutAndGrabsThreeFramesPerBlock(t *testing.T) {
	path := ffmpegVideo(t, t.TempDir(), 6)
	plan, err := planVideo(context.Background(), runner.NewExecRunner(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blocks) != 2 {
		t.Fatalf("a red then a blue half is two blocks, got %+v", plan.Blocks)
	}
	if b := plan.Blocks[0]; b.Start != 0 || b.End < 2.9 || b.End > 3.1 {
		t.Errorf("the cut is at 3 s: %+v", b.ShotRange)
	}
	for i, b := range plan.Blocks {
		if len(b.Frames) != FramesPerBlock {
			t.Errorf("block %d has %d frames", i, len(b.Frames))
		}
		for _, f := range b.Frames {
			if len(f) == 0 {
				t.Errorf("block %d has an empty frame", i)
			}
		}
	}
	left, _ := filepath.Glob(filepath.Join(os.TempDir(), "describe-*"))
	if len(left) != 0 {
		t.Errorf("temporary frames remain: %v", left)
	}
}

func TestPlanVideoWithNoCutAndTooLong(t *testing.T) {
	path := ffmpegVideo(t, t.TempDir(), 9)
	plan, err := planVideo(context.Background(), runner.NewExecRunner(), path, nil)
	if err != nil || len(plan.Blocks) != 2 {
		t.Fatalf("9 s with no cut is two blocks of 4.5 s: %v %+v", err, plan.Blocks)
	}
	long := filepath.Join(t.TempDir(), "long.mp4")
	if b, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "color=c=green:s=64x64:r=1", "-t", "125", "-pix_fmt", "yuv420p", long).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, b)
	}
	if _, err := planVideo(context.Background(), runner.NewExecRunner(), long, nil); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "120") {
		t.Errorf("a video over 120 s is refused: %v", err)
	}
}

func fakePlan() VideoPlan {
	frames := [][]byte{{1}, {2}, {3}}
	return VideoPlan{Duration: 12, Blocks: []BlockView{
		{ShotRange: ShotRange{Start: 0, End: 5}, Frames: frames},
		{ShotRange: ShotRange{Start: 5, End: 12}, Frames: frames},
	}}
}

func seeDescriber(t *testing.T, f *fakeOllama) *Describer {
	t.Helper()
	f.blockReply = `{"action": "A woman looks at the camera and raises one hand slowly.", "face": true}`
	f.lookReply = `{"subject": "A woman of thirty", "framing": "Medium close-up, fixed camera", "lighting": "Soft window light"}`
	return f.server(t)
}

func TestSeeVideoDescribesEveryBlockAndTheWholeVideo(t *testing.T) {
	f := newFake()
	d := seeDescriber(t, f)
	seen, err := d.SeeVideo(context.Background(), fakePlan(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen.Blocks) != 2 || !seen.Blocks[0].Face || seen.Blocks[1].Start != 5 || !strings.Contains(seen.Blocks[0].Action, "raises one hand") {
		t.Fatalf("blocks = %+v", seen.Blocks)
	}
	if seen.Look.Subject != "A woman of thirty" || seen.Look.Lighting != "Soft window light" || seen.Model != DefaultModel {
		t.Errorf("look/model = %+v %q", seen.Look, seen.Model)
	}
	ages, blocks, looks, threeImages := 0, 0, 0, 0
	for _, c := range f.chats {
		msgs := c["messages"].([]any)
		sys := msgs[0].(map[string]any)["content"].(string)
		switch {
		case strings.HasPrefix(sys, "You check a picture"):
			ages++
		case strings.HasPrefix(sys, "You are shown three frames"):
			blocks++
		case strings.HasPrefix(sys, "You are shown frames of ONE video"):
			looks++
		}
		if imgs, _ := msgs[1].(map[string]any)["images"].([]any); len(imgs) == 3 {
			threeImages++
		}
	}
	if ages != 2 || blocks != 2 || looks != 1 || threeImages != 7 { // the second look sees the same frames as the first
		t.Errorf("calls: age %d, block %d, look %d, with three frames %d", ages, blocks, looks, threeImages)
	}
	if len(f.unloaded) == 0 {
		t.Error("the model was not unloaded")
	}
}

func TestSeeVideoAMinorStopsEverythingBeforeDescribingAndNamesTheBlocks(t *testing.T) {
	f := newFake()
	d := seeDescriber(t, f)
	f.age = `{"people":1,"minor":true,"unclear":false}`
	seen, err := d.SeeVideo(context.Background(), fakePlan(), Options{})
	var mb *MinorBlocksError
	if !errors.Is(err, ErrMinor) || !errors.As(err, &mb) || len(seen.Blocks) != 0 {
		t.Fatalf("want ErrMinor and nothing described, got %v %+v", err, seen)
	}
	if len(mb.Blocks) != 2 || mb.Blocks[1].Block != 2 || mb.Blocks[1].Start != 5 || mb.Blocks[1].End != 12 {
		t.Errorf("every block that did not pass is named: %+v", mb.Blocks)
	}
	for _, want := range []string{"block 1 (0.0–5.0 s)", "block 2 (5.0–12.0 s)", "Cut those parts out", "nothing was described"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the message lacks %q: %v", want, err)
		}
	}
	for _, c := range f.chats {
		if strings.HasPrefix(c["messages"].([]any)[0].(map[string]any)["content"].(string), "You are shown") {
			t.Fatal("nothing may be described when a block is refused")
		}
	}
	if len(f.unloaded) == 0 {
		t.Error("the model was not unloaded after refusing")
	}
}

func TestSeeVideoARefusalIsReportedNotInvented(t *testing.T) {
	f := newFake()
	d := seeDescriber(t, f)
	f.blockReply = "I'm sorry, but I can't describe this."
	_, err := d.SeeVideo(context.Background(), fakePlan(), Options{})
	var re *RefusedError
	if !errors.As(err, &re) {
		t.Fatalf("want a RefusedError, got %v", err)
	}
}

func TestSeeVideoTakesAPlainTextAnswerAsTheActionWithNoFace(t *testing.T) {
	f := newFake()
	d := seeDescriber(t, f)
	f.blockReply = "A man in a yellow raincoat pulls a net out of grey water."
	seen, err := d.SeeVideo(context.Background(), fakePlan(), Options{})
	if err != nil || seen.Blocks[0].Face || !strings.Contains(seen.Blocks[0].Action, "yellow raincoat") {
		t.Fatalf("%v %+v", err, seen.Blocks)
	}
}

func TestSeeVideoRemoteProviderCapIsCheckedBeforeAnyCall(t *testing.T) {
	f := newFake()
	d := seeDescriber(t, f)
	d.MaxCalls = 2 // two blocks plan 2+1 = 3 calls
	_, err := d.SeeVideo(context.Background(), fakePlan(), Options{})
	if !errors.Is(err, ErrTooManyCalls) || len(f.chats) != 0 {
		t.Fatalf("want ErrTooManyCalls before any call, got %v with %d calls", err, len(f.chats))
	}
}

func TestVideoBlocksUsesTheSeam(t *testing.T) {
	d := &Describer{Blocks: func(ctx context.Context, path string) (VideoPlan, error) { return fakePlan(), nil }}
	plan, err := d.VideoBlocks(context.Background(), "x.mp4", nil)
	if err != nil || len(plan.Blocks) != 2 {
		t.Fatalf("%v %+v", err, plan)
	}
}
