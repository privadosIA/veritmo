package musicmotion

import (
	"math"
	"testing"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/platform/store"
)

func TestFilmTimes_TheWholeFilmIsCorrectedByWhatEachStepTook(t *testing.T) {
	reg := store.NewRegistry()
	RegisterStore(reg, Folders{})
	st, err := store.OpenMemory(reg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	before := TotalSecondsPerSecond(st, "miniature")
	draw := FilmStepSeconds("miniature", FilmDraw, 1, 1280, 720, 30)
	if before <= draw+2 {
		t.Fatalf("the whole film takes %v a second and the drawing alone %v", before, draw)
	}
	if got := FilmStepSeconds("miniature", FilmDraw, 100, 1920, 1080, 30); math.Abs(got-100*draw*2.25) > 0.01 {
		t.Errorf("drawing at 1080p: %v", got)
	}
	// planning took twice what was forecast: the whole is that much longer, and drawing is as it was
	for range 3 {
		if err := RecordFilmStep(st, "miniature", FilmThink, 100, 200); err != nil {
			t.Fatal(err)
		}
	}
	after := TotalSecondsPerSecond(st, "miniature")
	if want := before + filmSecondsPerSecond[FilmThink]; math.Abs(after-want) > 0.11 || FilmFactor(st, "miniature", FilmThink) != 2 || FilmFactor(st, "miniature", FilmDraw) != 1 {
		t.Errorf("after: %v, want %v; planning %v", after, want, FilmFactor(st, "miniature", FilmThink))
	}
	// what one look took to draw says nothing of the other, and the model's steps are the same for both
	other := TotalSecondsPerSecond(st, "diagram")
	if err := RecordFilmStep(st, "diagram", FilmDraw, 100, 50); err != nil || FilmFactor(st, "miniature", FilmDraw) != 1 || TotalSecondsPerSecond(st, "diagram") >= other || FilmFactor(st, "diagram", FilmThink) != 2 {
		t.Errorf("by look: %v %v", err, FilmFactor(st, "miniature", FilmDraw))
	}
	// a time that is not this machine's speed is left out
	if err := RecordFilmStep(st, "miniature", FilmHear, 100, 1); err != nil || FilmFactor(st, "miniature", FilmHear) != 1 {
		t.Errorf("hearing %v %v", FilmFactor(st, "miniature", FilmHear), err)
	}
	for range historyKeep + 5 {
		if err := RecordFilmStep(st, "miniature", FilmDraw, 100, 150); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(DBFilmHistory(st, filmKey("miniature", FilmDraw)).Ratios()); n != historyKeep {
		t.Errorf("%d ratios kept", n)
	}
}

// A vertical film of 1080x1920 is forecast at what each look was measured to take, not at its area alone.
func TestFilmTimes_AVerticalFilm(t *testing.T) {
	for look, times := range map[string]float64{"comic": 4.05, "diagram": 1.035, "miniature": 1.6425} {
		wide, tall := FilmStepSeconds(look, FilmDraw, 100, 1280, 720, 30), FilmStepSeconds(look, FilmDraw, 100, 1080, 1920, 30)
		if math.Abs(tall-wide*times) > 0.01 {
			t.Errorf("%s: %v vertical against %v wide", look, tall, wide)
		}
		if small := FilmStepSeconds(look, FilmDraw, 100, 720, 1280, 30); math.Abs(small-wide) > 0.01 {
			t.Errorf("%s: %v at 720x1280, that was not measured", look, small)
		}
	}
}

// A vertical film has its own times in each look: what the forecast of drawing it at 1080x1920 says, and the three steps with what this machine
// has taken.
func TestTheTimesOfAVerticalFilm(t *testing.T) {
	reg := store.NewRegistry()
	RegisterStore(reg, Folders{})
	st, err := store.OpenMemory(reg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, info := range looks.Infos() {
		drawing := VerticalSecondsPerSecond(st, info.Name)
		if want := FilmStepSeconds(info.Name, FilmDraw, 1, 1080, 1920, 30); math.Abs(drawing-want) > 0.051 {
			t.Errorf("%s: drawing %.2f, the forecast says %.2f", info.Name, drawing, want)
		}
		total := VerticalTotalSecondsPerSecond(st, info.Name)
		if want := drawing + filmSecondsPerSecond[FilmHear] + filmSecondsPerSecond[FilmThink]; math.Abs(total-want) > 0.1 {
			t.Errorf("%s: the whole film %.2f, the steps add %.2f", info.Name, total, want)
		}
	}
	before, drawBefore := VerticalTotalSecondsPerSecond(st, looks.Comic), VerticalSecondsPerSecond(st, looks.Comic)
	if err := RecordFilmStep(st, looks.Comic, FilmDraw, 100, 200); err != nil {
		t.Fatal(err)
	}
	if after := VerticalTotalSecondsPerSecond(st, looks.Comic); after <= before {
		t.Errorf("a machine that takes twice as long: %.1f, before %.1f", after, before)
	}
	// the drawing alone is corrected as the total is, in both shapes
	info, _ := looks.InfoOf(looks.Comic)
	if got := DrawSecondsPerSecond(st, looks.Comic); math.Abs(got-2*info.SecondsPerSecond) > 0.051 {
		t.Errorf("drawing on a machine that takes twice as long: %.1f, measured %.1f", got, info.SecondsPerSecond)
	}
	if got := VerticalSecondsPerSecond(st, looks.Comic); math.Abs(got-2*drawBefore) > 0.11 {
		t.Errorf("drawing a vertical film: %.1f, before %.1f", got, drawBefore)
	}
}
