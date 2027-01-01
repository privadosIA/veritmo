package videoedit

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/assistant/describe"
	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/music/musicmotion/looks/skeleton"
	"veritmo/internal/video/depthfigure"
)

func TestMemoryBudget_FollowsTheFreeMemoryAndRefusesBelowWhatWasMeasured(t *testing.T) {
	// the two cards of the machine it was measured on, idle
	for _, tc := range []struct {
		name            string
		free, seconds   int
		fits            bool
		atLeast, atMost float64
	}{
		{"16 GB, 5 s", 15898, 5, true, 13, 14.3},
		{"16 GB, 2 s", 15898, 2, true, 14.5, 14.8},
		{"12 GB, 2 s", 11637, 2, true, 10.5, 10.7},
		{"12 GB, 5 s", 11637, 5, false, 0, 0},
		{"12 GB with a browser open", 10800, 2, false, 0, 0},
	} {
		got, ok := MemoryBudget(tc.free, tc.seconds)
		if ok != tc.fits || (ok && (got < tc.atLeast || got > tc.atMost)) {
			t.Errorf("%s: %.2f GiB, %v", tc.name, got, ok)
		}
		if tc.fits != (tc.free >= NeededFreeMB(tc.seconds)) {
			t.Errorf("%s: NeededFreeMB(%d) = %d says otherwise", tc.name, tc.seconds, NeededFreeMB(tc.seconds))
		}
	}
	for total, want := range map[int]int{16311: 18, 12282: 6, 8192: 2, 4096: 0} {
		if got := MotionLimit(total); got != want {
			t.Errorf("%d MB joins up to %d s, not %d", total, got, want)
		}
	}
	for total, want := range map[int]struct {
		engine string
		most   int
	}{16311: {EngineVace14B, 5}, 24564: {EngineVace14B, 5}, 12282: {EngineVace14B, 2}, 8192: {EngineVace13, 2}, 4096: {"", 0}} {
		if engine, most := MotionModelFor(total); engine != want.engine || most != want.most {
			t.Errorf("%d MB: %q %d", total, engine, most)
		}
	}
}

// gestureJob is a job of motion control on a kept movement of the given seconds, in which the figure walks away walk metres along x.
func gestureJob(t *testing.T, seconds int, walk float64, settings map[string]any) Job {
	t.Helper()
	job := motionJob(t, settings, 480, 866)
	n := seconds * gestures.MotionFPS
	m := gestures.Motion{Root: make([]float32, n*3), Turns: make([]float32, n*skeleton.Joints*4)}
	for f := range n {
		m.Root[f*3] = float32(walk * float64(f) / float64(n))
		m.Root[f*3+1] = 1
	}
	for i := 3; i < len(m.Turns); i += 4 {
		m.Turns[i] = 1
	}
	raw, err := gestures.Export(gestures.Movement{Title: "test", Motion: m})
	if err != nil {
		t.Fatal(err)
	}
	job.Video, job.Gesture = "", filepath.Join(job.Dir, "movement.json")
	if err := os.WriteFile(job.Gesture, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return job
}

func TestMotionControl_AKeptMovementRunsThe14BOnTheCardWithItsBudget(t *testing.T) {
	c := motionCatalog()
	withModels(t)
	c.Cards = cardsOf(16311)
	sd := &sdStandIn{frames: 81}
	c.RunSD = sd.run
	job := gestureJob(t, 8, 0, map[string]any{"prompt": "a woman waves <lora:something:1>"})
	job.GPU = "1"
	res, err := c.runMotionControl(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(res.Notes, "\n"), "slowed") {
		t.Errorf("a figure that stands was not slowed: %v", res.Notes)
	}
	if sd.program != "sd-ideogram" || res.Engine != EngineVace14B {
		t.Errorf("program %q, engine %q", sd.program, res.Engine)
	}
	for flag, want := range map[string]string{"--video-frames": "81", "--vace-strength": "0.6", "--steps": "4", "--high-noise-steps": "4", "--cfg-scale": "1", "-W": "480", "-H": "832"} {
		if got := arg(sd.args, flag); got != want {
			t.Errorf("%s = %q, want %q", flag, got, want)
		}
	}
	if budget, _ := MemoryBudget(16011, 5); arg(sd.args, "--max-vram") != trimFloat(budget) {
		t.Errorf("--max-vram %s, want %s (the memory free by now)", arg(sd.args, "--max-vram"), trimFloat(budget))
	}
	if p := arg(sd.args, "-p"); strings.Contains(p, "something") || !strings.Contains(p, "|high_noise|wan2.2_t2v_A14b_high_noise") {
		t.Errorf("prompt = %q: only the LoRAs of the recipe", p)
	}
	if !strings.Contains(strings.Join(sd.env, " "), "CUDA_VISIBLE_DEVICES=1") {
		t.Errorf("env = %v", sd.env)
	}
	control := arg(sd.args, "--control-video")
	if err := checkControlFrames(control, 81); err != nil {
		t.Error(err)
	}
}

func TestMotionControl_WhatDoesNotFitIsRefusedBeforeSd(t *testing.T) {
	c := motionCatalog()
	withModels(t)
	c.Cards = func() ([]Card, error) {
		return []Card{{Index: "0", Name: "RTX 4070", TotalMB: 12282, FreeMB: 9000}}, nil
	}
	sd := &sdStandIn{frames: 33}
	c.RunSD = sd.run
	_, err := c.runMotionControl(context.Background(), gestureJob(t, 8, 0, nil))
	if err == nil || !strings.Contains(err.Error(), "does not fit") || !strings.Contains(err.Error(), "8.8 GB") || sd.args != nil {
		t.Errorf("err = %v, sd %v", err, sd.args)
	}
	c.Cards = cardsOf(12282)
	if _, err := c.runMotionControl(context.Background(), gestureJob(t, 10, 0, map[string]any{"seconds": 10.0})); err == nil || !strings.Contains(err.Error(), "up to 6 s") {
		t.Errorf("10 s on 12 GB: %v", err)
	}
}

// Who cannot be checked is not animated: sd is never launched and there is no result.
func TestMotionControl_NobodyIsAnimatedWhoseAgeCannotBeChecked(t *testing.T) {
	unclear := fmt.Errorf("the picture: %w", describe.ErrAgeUnclear)
	minor := fmt.Errorf("the picture: %w", describe.ErrMinor)
	for name, tc := range map[string]struct {
		age     AgeGate
		want    string
		deletes bool
	}{
		"no judge can run": {&fakeGate{err: &describe.AgeCheckError{Err: errors.New("gemma4:26b is not installed")}}, "gemma4:26b", false},
		"cannot be judged": {&fakeGate{err: unclear}, `.png": it cannot be confirmed that the person in it is an adult`, false},
		"in the video":     {&fakeGate{err: fmt.Errorf("%w: %w", describe.ErrInVideo, describe.ErrAgeUnclear)}, `.mp4": it cannot be confirmed that the person in it is an adult`, false},
		"nobody":           {&fakeGate{err: describe.ErrNobody}, "no person", false},
		"no gate at all":   {nil, "nobody to check", false},
		"a minor":          {&fakeGate{err: minor}, "it cannot be confirmed that the person in it is an adult", true},
	} {
		t.Run(name, func(t *testing.T) {
			c := motionCatalog()
			withModels(t)
			c.Age = tc.age
			v, sd := &stubVision{ready: true, people: true}, &sdStandIn{frames: 33}
			withStubs(c, v, sd)
			job := motionJob(t, nil, 480, 866) // from a video
			_, err := c.runMotionControl(context.Background(), job)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v", err)
			}
			if sd.args != nil || v.called != 0 {
				t.Error("something was made before the age was checked")
			}
			if _, err := os.Stat(filepath.Join(job.OutDir, ResultName)); err == nil {
				t.Error("there is a result")
			}
			_, pictureErr := os.Stat(job.Image)
			_, videoErr := os.Stat(job.Video)
			if deleted := os.IsNotExist(pictureErr) && os.IsNotExist(videoErr); deleted != tc.deletes {
				t.Errorf("files deleted: %v, want %v", deleted, tc.deletes)
			}
		})
	}
}

func TestMotionControl_TheJudgeSeesThePictureAndFramesOfThePartOfTheVideoUsed(t *testing.T) {
	c := motionCatalog()
	withModels(t)
	gate := &fakeGate{}
	c.Age = gate
	withStubs(c, &stubVision{ready: true, people: true}, &sdStandIn{frames: 33})
	if _, err := c.runMotionControl(context.Background(), motionJob(t, nil, 480, 866)); err != nil {
		t.Fatal(err)
	}
	if gate.asked != 1 || gate.frames < 5 || gate.frames > ageFrames {
		t.Errorf("asked %d times, with %d frames", gate.asked, gate.frames)
	}
}

// blob writes a black picture with a white rectangle.
func blob(t *testing.T, path string, w, h int, r image.Rectangle) {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetGray(x, y, color.Gray{200})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestFraming_TheControlTakesTheSizeAndTheCutOfThePersonOfThePicture(t *testing.T) {
	w, h := 480, 832
	// a person cut at the hips: head at 80, the bottom edge of the picture
	s := silhouette{left: 120, top: 80, right: 360, bottom: 830, head: 240}
	f := frameFromMask(s, depthfigure.Half, 1, h)
	if f.Cut != depthfigure.Half || f.Low != float64(h) || f.Top != 80 {
		t.Errorf("half: %+v", f)
	}
	if f := frameFromMask(silhouette{left: 150, top: 60, right: 330, bottom: 700, head: 240}, "", 1, h); f.Cut != depthfigure.Full {
		t.Errorf("a person that ends above the edge is a whole body: %+v", f)
	}

	// a whole body of 600 pixels in the source, matched to a person cut at the hips
	dir := t.TempDir()
	for i := range 33 {
		blob(t, filepath.Join(dir, fmt.Sprintf("%04d.png", i+1)), w, h, image.Rect(200, 100, 280, 700))
	}
	used, why, err := reframeControl(dir, f, w, h, []int{33})
	if err != nil || used != 33 || why != "" {
		t.Fatalf("%d %q %v", used, why, err)
	}
	img, err := readPNG(filepath.Join(dir, "0001.png"))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := silhouetteOf(img, 8)
	// half a body of the source (300 px) fills from the head of the picture to the bottom edge (752 px)
	if !ok || got.top < 76 || got.top > 84 || got.bottom != h || got.right-got.left < 180 {
		t.Errorf("moved to %+v", got)
	}
}

func TestFraming_AClipIsCutBeforeThePeopleOfTheVideoWalkOut(t *testing.T) {
	w, h := 832, 480
	dir := t.TempDir()
	for i := range 81 {
		x := 300 + i*9 // out of the picture after about 3.5 s
		blob(t, filepath.Join(dir, fmt.Sprintf("%04d.png", i+1)), w, h, image.Rect(min(x, w-4), 100, min(x+60, w), 420))
	}
	used, why, err := reframeControl(dir, depthfigure.Frame{Cut: depthfigure.Full, Top: 100, Low: 420, MiddleOfX: 330}, w, h, []int{81, 65, 49, 33})
	if err != nil || used >= 81 || !strings.Contains(why, "walk out") {
		t.Fatalf("%d %q %v", used, why, err)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*.png")); len(files) != used {
		t.Errorf("%d files, %d used", len(files), used)
	}
}

func TestPiecesOf_ShareNinePicturesAndCoverTheClip(t *testing.T) {
	for _, tc := range []struct{ total, window, pieces int }{{33, 33, 1}, {81, 81, 1}, {97, 81, 2}, {161, 81, 3}, {297, 81, 4}, {81, 33, 3}, {105, 33, 4}} {
		got := PiecesOf(tc.total, tc.window)
		made := got[0]
		for _, n := range got[1:] {
			made += n - joinPictures
		}
		for _, n := range got {
			if n > tc.window || n < FramesFor(MinMotionSeconds) || (n-1)%4 != 0 {
				t.Errorf("%d in %d: a piece of %d", tc.total, tc.window, n)
			}
		}
		if len(got) != tc.pieces || made < tc.total {
			t.Errorf("%d in %d: %v makes %d", tc.total, tc.window, got, made)
		}
	}
}

func TestMotionControl_AClipLongerThanOneRunIsJoinedFromPieces(t *testing.T) {
	c := motionCatalog()
	withModels(t)
	c.Cards = cardsOf(16311)
	sd := &sdStandIn{}
	c.RunSD = sd.run
	job := gestureJob(t, 10, 0, map[string]any{"seconds": 10.0})
	res, err := c.runMotionControl(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if len(sd.calls) != 3 || len(res.Pieces) != 3 {
		t.Fatalf("%d runs, pieces %v", len(sd.calls), res.Pieces)
	}
	if n, err := countFrames(context.Background(), filepath.Join(job.OutDir, ResultName)); err != nil || n != 161 {
		t.Errorf("%d pictures, %v", n, err)
	}
	// the first piece is given the picture; the next ones the last picture they share with the one before
	if arg(sd.calls[0], "-i") != job.Image || arg(sd.calls[1], "-i") != filepath.Join(arg(sd.calls[1], "--control-video"), "0009.png") {
		t.Errorf("pictures given: %q, %q", arg(sd.calls[0], "-i"), arg(sd.calls[1], "-i"))
	}
}

func TestMotionControl_AClipIsNotJoinedWhereTheFigureShowsItsBack(t *testing.T) {
	c := motionCatalog()
	withModels(t)
	c.Cards = cardsOf(16311)
	sd := &sdStandIn{}
	c.RunSD = sd.run
	job := gestureJob(t, 10, 0, map[string]any{"seconds": 10.0})
	// the figure turns its back after three seconds and stays so
	raw, err := os.ReadFile(job.Gesture)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := gestures.Import(raw)
	if err != nil {
		t.Fatal(err)
	}
	for f := 3 * gestures.MotionFPS; f < kept.Motion.Frames(); f++ {
		hips := kept.Motion.Turns[f*skeleton.Joints*4:]
		hips[1], hips[3] = 1, 0 // half a turn about the vertical
	}
	if raw, err = gestures.Export(kept); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(job.Gesture, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := c.runMotionControl(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if len(sd.calls) != 1 || res.Duration > 5.1 || !strings.Contains(strings.Join(res.Notes, "\n"), "in one run") {
		t.Errorf("%d runs, %.1f s: %v", len(sd.calls), res.Duration, res.Notes)
	}
}

func TestMatchColour_TheNextPieceTakesTheColourOfTheOneBefore(t *testing.T) {
	flat := func(a, b uint8) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 2, 1))
		copy(img.Pix, []byte{a, a, a, 255, b, b, b, 255})
		return img
	}
	next := []*image.RGBA{flat(60, 100), flat(60, 100)}
	matchColour([]*image.RGBA{flat(100, 180)}, next)
	if got := next[1].Pix; got[0] != 100 || got[4] != 180 || got[3] != 255 {
		t.Errorf("matched to %v", got)
	}
}
