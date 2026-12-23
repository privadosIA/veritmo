package pattern

import (
	"errors"
	"math"
	"testing"

	"veritmo/internal/project/config"
)

func cells(n int, on ...int) []config.PatternCell {
	out := make([]config.PatternCell, n)
	for _, i := range on {
		out[i].On = true
	}
	return out
}

func pat(from, to int, rows ...config.PatternRow) config.Pattern {
	return config.Pattern{Name: "p", Kit: "k", Steps: 16, Step: "1/16", FromBar: from, ToBar: to, Rows: rows}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestGridWithoutBeatsOrTempoRefuses(t *testing.T) {
	if err := (Grid{}).Check(); !errors.Is(err, ErrNoGrid) {
		t.Errorf("%v", err)
	}
	if _, err := Hits(pat(1, 3, config.PatternRow{Sound: "k", Cells: cells(16, 0)}), Grid{}); !errors.Is(err, ErrNoGrid) {
		t.Errorf("hits: %v", err)
	}
	if _, err := Steps(pat(1, 3), Grid{Beats: []float64{1}}); !errors.Is(err, ErrNoGrid) {
		t.Errorf("one beat is not a grid: %v", err)
	}
}

func TestSteadyTempoGrid(t *testing.T) {
	g := Grid{BPM: 120, Phase: 0.25} // a beat every 0.5 s, the first at 0.25 s
	if g.Source() != SourceBPM {
		t.Error("source")
	}
	if !near(g.BeatTime(0), 0.25) || !near(g.BeatTime(4), 2.25) || !near(g.BeatTime(0.25), 0.375) {
		t.Errorf("%v %v %v", g.BeatTime(0), g.BeatTime(4), g.BeatTime(0.25))
	}
	if !near(g.BarTime(1), 0.25) || !near(g.BarTime(9), 16.25) {
		t.Errorf("bars: %v %v", g.BarTime(1), g.BarTime(9))
	}
}

func TestDriftingBeatsAreFollowed(t *testing.T) {
	// the song speeds up: beats 0.6 s apart, then 0.5 s apart
	g := Grid{BPM: 100, Beats: []float64{0, 0.6, 1.2, 1.8, 2.4, 2.9, 3.4, 3.9, 4.4}}
	if g.Source() != SourceBeats {
		t.Error("source")
	}
	if !near(g.BeatTime(4), 2.4) || !near(g.BeatTime(4.5), 2.65) || !near(g.BarTime(2), 2.4) {
		t.Errorf("%v %v", g.BeatTime(4.5), g.BarTime(2))
	}
	// the fixed tempo of 100 would put bar 2 at 2.4 too, but beat 7 differs: 4.2 against the real 3.9
	if near(g.BeatTime(7), 60.0/100*7) {
		t.Error("the grid follows the BPM instead of the beats")
	}
	// after the last beat it goes on at the pace of the last interval; before the first at the pace of the first
	if !near(g.BeatTime(10), 4.4+2*0.5) || !near(g.BeatTime(-1), -0.6) {
		t.Errorf("%v %v", g.BeatTime(10), g.BeatTime(-1))
	}
}

func TestStepsFillTheBarsAndRepeat(t *testing.T) {
	g := Grid{BPM: 120} // a bar lasts 2 s, a 1/16 step 0.125 s
	p := pat(2, 4, config.PatternRow{Sound: "k", Cells: cells(16, 0)})
	s, err := Steps(p, g)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 32 || s[0].Bar != 2 || s[0].Step != 1 || !near(s[0].At, 2) || s[16].Bar != 3 || s[16].Step != 1 || !near(s[16].At, 4) || s[31].Step != 16 || !near(s[31].At, 5.875) {
		t.Errorf("%d steps, first %+v, 17th %+v, last %+v", len(s), s[0], s[16], s[31])
	}
	// a pattern of 8 steps of 1/16 is half a bar and repeats twice in each
	p.Steps = 8
	p.Rows[0].Cells = cells(8, 0)
	s, _ = Steps(p, g)
	if len(s) != 32 || s[8].Step != 1 || s[8].Bar != 2 || s[15].Step != 8 || s[16].Bar != 3 {
		t.Errorf("%+v %+v", s[8], s[16])
	}
	// 1/8 steps: 8 per bar; 1/32: 32 per bar
	p.Step = "1/8"
	if s, _ = Steps(p, g); len(s) != 16 {
		t.Errorf("1/8: %d", len(s))
	}
	p.Step = "1/32"
	if s, _ = Steps(p, g); len(s) != 64 {
		t.Errorf("1/32: %d", len(s))
	}
}

func TestAPatternThatDoesNotDivideTheBarsStopsAtToBar(t *testing.T) {
	g := Grid{BPM: 120}
	p := pat(1, 2, config.PatternRow{Sound: "k", Cells: cells(16, 0)})
	p.Steps = 12 // three beats: it starts again in the middle of the bar and the bar is cut at its end
	p.Rows[0].Cells = cells(12, 0)
	h, _ := Hits(p, g)
	if len(h) != 2 || !near(h[0].At, 0) || !near(h[1].At, 1.5) { // 12 steps of 0.125 s: the second repeat starts at 1.5 s
		t.Errorf("%+v", h)
	}
}

func TestHitsFollowTheDriftingBeats(t *testing.T) {
	// 8 bars of a song whose beats are 0.5 s apart until bar 3 and 0.4 s apart after it
	var beats []float64
	t0 := 0.0
	for b := 0; b < 40; b++ {
		beats = append(beats, t0)
		if b < 8 {
			t0 += 0.5
		} else {
			t0 += 0.4
		}
	}
	g := Grid{BPM: 120, Beats: beats}
	// a kick on the first step of each bar: it must fall on the beat of the bar, not on a fixed 2 s
	p := pat(1, 6, config.PatternRow{Sound: "k", Cells: cells(16, 0)})
	h, err := Hits(p, g)
	if err != nil || len(h) != 5 {
		t.Fatalf("%d %v", len(h), err)
	}
	want := []float64{0, 2, 4, 5.6, 7.2}
	for i, w := range want {
		if !near(h[i].At, w) {
			t.Errorf("bar %d at %v, want %v", i+1, h[i].At, w)
		}
	}
}

func TestHitsVelocityRepeatMuteAndSolo(t *testing.T) {
	g := Grid{BPM: 120}
	hat := cells(16, 0, 2)
	half := 0.5
	hat[2].Velocity = &half
	hat[2].Repeat = 2
	kick := config.PatternRow{Sound: "kick", Cells: cells(16, 0)}
	h, err := Hits(pat(1, 2, kick, config.PatternRow{Sound: "hat", Cells: hat}), g)
	if err != nil {
		t.Fatal(err)
	}
	// kick at 0, hat at 0, hat at step 3 (0.25 s) twice: at 0.25 and 0.3125 (half a step later), at velocity 0.5
	if len(h) != 4 || !near(h[2].At, 0.25) || !near(h[3].At, 0.3125) || h[2].Velocity != 0.5 || h[3].Row != 1 {
		t.Errorf("%+v", h)
	}
	// a muted row is silent
	muted := config.PatternRow{Sound: "hat", Cells: hat, Mute: true}
	if h, _ = Hits(pat(1, 2, kick, muted), g); len(h) != 1 {
		t.Errorf("mute: %+v", h)
	}
	// with a solo only the soloed rows play, and a muted soloed row is still silent
	solo := config.PatternRow{Sound: "hat", Cells: hat, Solo: true}
	if h, _ = Hits(pat(1, 2, kick, solo), g); len(h) != 3 || h[0].Row != 1 {
		t.Errorf("solo: %+v", h)
	}
	solo.Mute = true
	if h, _ = Hits(pat(1, 2, kick, solo), g); len(h) != 0 {
		t.Errorf("muted solo: %+v", h)
	}
	// a velocity of 0 plays nothing
	zero := 0.0
	quiet := cells(16, 0)
	quiet[0].Velocity = &zero
	if h, _ = Hits(pat(1, 2, config.PatternRow{Sound: "k", Cells: quiet}), g); len(h) != 0 {
		t.Errorf("velocity 0: %+v", h)
	}
}

func TestARepeatNeverPlaysPastTheLastBar(t *testing.T) {
	g := Grid{BPM: 120}
	c := cells(16, 15)
	c[15].Repeat = 4
	h, _ := Hits(pat(1, 2, config.PatternRow{Sound: "k", Cells: c}), g) // the last step of the only bar, four times inside it
	if len(h) != 4 || h[3].At >= g.BarTime(2) {
		t.Errorf("%+v", h)
	}
}

func TestDescribe(t *testing.T) {
	if got := Describe(pat(9, 17)); got != "16 steps of 1/16 over bars 9 to 17 (8 bars)" {
		t.Errorf("%q", got)
	}
}

func TestOffsetAndTempoRatioAreManualAdjustments(t *testing.T) {
	g := Grid{BPM: 120} // a beat 0.5 s, a 1/16 step 0.125 s
	row := config.PatternRow{Sound: "k", Cells: cells(16, 0, 4)}
	base := pat(1, 2, row)
	at := func(p config.Pattern) []float64 {
		h, err := Hits(p, g)
		if err != nil {
			t.Fatal(err)
		}
		var out []float64
		for _, x := range h {
			out = append(out, x.At)
		}
		return out
	}
	if got := at(base); len(got) != 2 || !near(got[0], 0) || !near(got[1], 0.5) {
		t.Fatalf("plain: %v", got)
	}
	// two steps later, and 10 ms earlier on top: the two add
	p := base
	p.OffsetSteps, p.OffsetMS = 2, -10
	if got := at(p); len(got) != 2 || !near(got[0], 0.24) || !near(got[1], 0.74) {
		t.Errorf("offset: %v", got)
	}
	// a negative offset moves it earlier: the first hit is before bar 1 and is dropped by the render, not here
	p = base
	p.OffsetSteps = -1
	if got := at(p); !near(got[0], -0.125) || !near(got[1], 0.375) {
		t.Errorf("negative: %v", got)
	}
	// the offset is in steps of the grid, so it follows a drifting song: bar 2 starts later than 2 s here
	d := Grid{Beats: []float64{0, 0.5, 1, 1.5, 2.1, 2.7, 3.3, 3.9, 4.5, 5.1}}
	q := pat(2, 3, config.PatternRow{Sound: "k", Cells: cells(16, 0)})
	q.OffsetSteps = 4 // one beat
	h, _ := Hits(q, d)
	if len(h) != 1 || !near(h[0].At, 2.7) {
		t.Errorf("drift: %+v", h)
	}
	// a tempo ratio of 2: the steps are half as long, so the 16 steps fill half a bar and start again
	r := pat(1, 2, config.PatternRow{Sound: "k", Cells: cells(16, 0)})
	r.TempoRatio = 2
	h, _ = Hits(r, g)
	if len(h) != 2 || !near(h[0].At, 0) || !near(h[1].At, 1) {
		t.Errorf("ratio 2: %+v", h)
	}
	// 1.5 and a step of 1/8: the grid's 2/3 beat steps
	r = pat(1, 2, config.PatternRow{Sound: "k", Cells: cells(16, 0, 1)})
	r.Step, r.TempoRatio = "1/8", 1.5
	h, _ = Hits(r, g)
	if len(h) < 2 || !near(h[1].At-h[0].At, 0.5/1.5*0.5) {
		t.Errorf("ratio 1.5: %+v", h)
	}
	// Steps reports the same times as Hits
	p = base
	p.OffsetSteps, p.OffsetMS = 2, -10
	s, _ := Steps(p, g)
	if !near(s[0].At, 0.24) || s[0].Step != 1 {
		t.Errorf("steps: %+v", s[0])
	}
}
