package musicmotion

import (
	"context"
	"math"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/music/songmap"
)

// excerptSong is a song of 150 s at 100 bpm, its first beat at 0.3: two verses and two choruses of lines of four words, a stretch nobody
// sings in the middle, and the second chorus the loudest.
func excerptSong(t *testing.T) (looks.Plan, songmap.Map) {
	t.Helper()
	m := songmap.Map{Version: songmap.Version, Duration: 150, BPM: 100, LoudnessHop: 0.5}
	for b := 0.3; b < m.Duration; b += 0.6 {
		m.Beats = append(m.Beats, millis(b))
	}
	m.Sections = []songmap.Section{{Tag: "intro", Start: 0, End: 8}, {Tag: "verse", Start: 8, End: 40}, {Tag: "chorus", Start: 40, End: 72},
		{Tag: "bridge", Start: 72, End: 96}, {Tag: "verse", Start: 96, End: 118}, {Tag: "chorus", Start: 118, End: 150}}
	line := 0
	sing := func(at float64, text string) {
		for _, w := range strings.Fields(text) {
			m.Words = append(m.Words, songmap.Word{Text: w, Start: millis(at), End: millis(at + 0.7), Line: line, Heard: true})
			at += 0.75
		}
		line++
	}
	for i := 0; i < 7; i++ {
		sing(8.4+4.5*float64(i), []string{"the city wakes up", "a light goes on", "somebody walks alone", "the rain comes down", "a door is open", "the night was long", "nobody says goodbye"}[i])
	}
	for _, at := range []float64{40.6, 48, 55.5, 63, 68.5} { // the last one ends at 71.45
		sing(at, "lights of the city")
	}
	for i := 0; i < 4; i++ {
		sing(96.5+5*float64(i), []string{"morning finds me here", "coffee on the table", "letters never sent", "one more quiet day"}[i])
	}
	for i := 0; i < 5; i++ {
		sing(118.5+6*float64(i), "lights of the city")
	}
	for i := 0; i < int(m.Duration/m.LoudnessHop); i++ {
		v := 0.2
		if float64(i)*m.LoudnessHop >= 118 {
			v = 0.5
		}
		m.Loudness = append(m.Loudness, v)
	}
	plan, _, err := looks.MakePlan(context.Background(), looks.PlanInput{Look: looks.Diagram, Title: "s", BPM: m.BPM, Scenes: looks.FilmScenes(m)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return plan, m
}

// checkExcerpt checks what an excerpt cut from a second to another has of its song: no line split, every word and every bar where it was.
func checkExcerpt(t *testing.T, plan looks.Plan, m songmap.Map, from, to float64) {
	t.Helper()
	var lines []int
	for _, w := range m.Words {
		if !slices.Contains(lines, w.Line) {
			lines = append(lines, w.Line)
		}
	}
	for _, l := range lines {
		in, out := 0, 0
		for _, w := range m.Words {
			if w.Line != l {
				continue
			}
			if w.Start >= from-0.001 && w.End <= to+0.001 {
				in++
			} else if w.End <= from+0.001 || w.Start >= to-0.001 {
				out++
			} else {
				t.Errorf("%.2f-%.2f cuts the word %q (%.2f-%.2f)", from, to, w.Text, w.Start, w.End)
			}
		}
		if in > 0 && out > 0 {
			t.Errorf("%.2f-%.2f cuts line %d in two", from, to, l)
		}
	}
	p, cut := Excerpt(plan, m, from, to)
	if math.Abs(cut.Duration-(to-from)) > 0.001 {
		t.Errorf("%.2f-%.2f lasts %.3f", from, to, cut.Duration)
	}
	var want, got []string
	for _, w := range m.Words {
		if w.Start >= from-0.001 && w.Start < to {
			want = append(want, w.Text)
		}
	}
	for _, s := range p.Scenes {
		for _, l := range s.Read() {
			for _, w := range l.Words {
				got = append(got, w.Text)
				if !slices.ContainsFunc(m.Words, func(o songmap.Word) bool {
					return o.Text == w.Text && math.Abs(o.Start-from-w.Start) < 0.002 && math.Abs(o.End-from-w.End) < 0.002
				}) {
					t.Errorf("%.2f-%.2f: %q is read at %.3f, which is not when it sounds", from, to, w.Text, w.Start)
				}
				if w.Start < s.Start-0.01 || w.Start >= s.End {
					t.Errorf("%.2f-%.2f: %q (%.2f) is outside its scene %.2f-%.2f", from, to, w.Text, w.Start, s.Start, s.End)
				}
			}
		}
	}
	if strings.Join(want, " ") != strings.Join(got, " ") {
		t.Errorf("%.2f-%.2f reads %q, not %q", from, to, got, want)
	}
	var bars, cutBars []float64
	for _, b := range looks.Downbeats(m.Beats, m.BeatBase) {
		if b >= from-0.001 && b < to {
			bars = append(bars, millis(b-from))
		}
	}
	for _, b := range looks.Downbeats(cut.Beats, cut.BeatBase) {
		if b >= -0.001 && b < cut.Duration-0.001 {
			cutBars = append(cutBars, millis(b))
		}
	}
	if !slices.EqualFunc(bars, cutBars, func(a, b float64) bool { return math.Abs(a-b) < 0.002 }) {
		t.Errorf("%.2f-%.2f: the bars fall at %v, not at %v", from, to, cutBars, bars)
	}
	if problems := p.Check(); len(problems) > 0 {
		t.Errorf("%.2f-%.2f: the plan cannot be drawn: %v", from, to, problems)
	}
	if err := LookScript(p.Look, p, cut).validateLook(cut); err != nil {
		t.Errorf("%.2f-%.2f: %v", from, to, err)
	}
	// asking for what was given gives the same
	if a, b, err := ExcerptPlace(plan, m, from, to); err != nil || math.Abs(a-from) > 0.002 || math.Abs(b-to) > 0.002 {
		t.Errorf("asked again %.3f-%.3f: %.3f-%.3f %v", from, to, a, b, err)
	}
}

func TestExcerpt_BothLinesWhole(t *testing.T) {
	plan, m := excerptSong(t)
	// a line begins at 40.6 and another ends at 71.45; what is asked falls inside both
	from, to, err := ExcerptPlace(plan, m, 41.2, 70.9)
	if err != nil {
		t.Fatal(err)
	}
	if from > 40.6 || from < 39.7 || to < 71.45 || to > 72.0 {
		t.Errorf("cut at %.3f-%.3f", from, to)
	}
	checkExcerpt(t, plan, m, from, to)
	if out := ExcerptOut(plan, m, to); out < 0.05 || out > 0.5 || to-out < 71.449 {
		t.Errorf("the sound goes out in %.3f s from %.3f: the last word ends at 71.45", out, to-out)
	}
}

func TestExcerpt_AnywhereItIsAsked(t *testing.T) {
	plan, m := excerptSong(t)
	cuts := 0
	for at := 0.0; at < m.Duration-30; at += 0.83 {
		for _, seconds := range []float64{16, 31.4, 58} {
			if at+seconds > m.Duration {
				continue
			}
			from, to, err := ExcerptPlace(plan, m, at, at+seconds)
			if err != nil {
				// near the shortest, the places within reach may all leave less than it
				if e := err.(*CutError); (e.Reason != ReasonExcerptNoPlace || len(e.Values) == 0) && (e.Reason != ReasonExcerptLength || seconds > 17) {
					t.Errorf("%.2f+%g: %s %v", at, seconds, e.Reason, e.Values)
				}
				continue
			}
			cuts++
			if math.Abs(from-at) > 1.501 || math.Abs(to-at-seconds) > 2.001 || to-from < 14.999 || to-from > 60.001 {
				t.Errorf("%.2f+%g moved to %.3f-%.3f", at, seconds, from, to)
			}
			checkExcerpt(t, plan, m, from, to)
		}
	}
	if cuts < 250 {
		t.Errorf("only %d cuts", cuts)
	}
}

func TestExcerpt_WhatCannotBeCut(t *testing.T) {
	plan, m := excerptSong(t)
	for _, c := range []struct {
		from, to float64
		reason   string
	}{{10, 100, ReasonExcerptLength}, {10, 20, ReasonExcerptLength}, {-1, 30, ReasonExcerptOutOfSong}, {140, 175, ReasonExcerptOutOfSong},
		{40, 30, ReasonExcerptOutOfSong}, {math.NaN(), 30, ReasonExcerptOutOfSong}} {
		_, _, err := ExcerptPlace(plan, m, c.from, c.to)
		if e, ok := err.(*CutError); !ok || e.Reason != c.reason {
			t.Errorf("%g-%g: %v", c.from, c.to, err)
		}
	}
}

// An excerpt of an excerpt keeps the bars of the song.
func TestExcerpt_OfAnExcerpt(t *testing.T) {
	plan, m := excerptSong(t)
	from, to, err := ExcerptPlace(plan, m, 40, 96)
	if err != nil {
		t.Fatal(err)
	}
	p, cut := Excerpt(plan, m, from, to)
	a, b, err := ExcerptPlace(p, cut, 7, 30)
	if err != nil {
		t.Fatal(err)
	}
	checkExcerpt(t, p, cut, a, b)
	_, twice := Excerpt(p, cut, a, b)
	_, once := Excerpt(plan, m, millis(from+a), millis(from+b))
	if !slices.EqualFunc(looks.Downbeats(twice.Beats, twice.BeatBase), looks.Downbeats(once.Beats, once.BeatBase), func(x, y float64) bool { return math.Abs(x-y) < 0.002 }) {
		t.Errorf("bars %v and %v", looks.Downbeats(twice.Beats, twice.BeatBase), looks.Downbeats(once.Beats, once.BeatBase))
	}
}

func TestExcerpt_Proposed(t *testing.T) {
	plan, m := excerptSong(t)
	got := Excerpts(plan, m, 30)
	if len(got) != 3 || got[0].Why != ExcerptChorus || got[0].FirstLine != "lights of the city" || math.Abs(got[0].From-40) > 2 {
		t.Fatalf("%+v", got)
	}
	for i, p := range got {
		checkExcerpt(t, plan, m, p.From, p.To)
		if n := p.To - p.From; math.Abs(n-30) > 5 {
			t.Errorf("%+v lasts %.1f", p, n)
		}
		for _, q := range got[:i] {
			if min(p.To, q.To)-max(p.From, q.From) > min(p.To-p.From, q.To-q.From)/2 {
				t.Errorf("%+v and %+v are much the same", p, q)
			}
		}
	}
	// the chorus ends with its last line, at 71.45, and not with what follows it
	if to := got[0].To; to < 71.45 || to > 72.01 {
		t.Errorf("the chorus ends at %.2f", to)
	}
	// with no parts, the lines that are sung again
	bare := m
	bare.Sections = nil
	if got := Excerpts(plan, bare, 30); len(got) == 0 || got[0].Why != ExcerptRepeated {
		t.Errorf("%+v", got)
	}
	// with no lyric, the loudest stretch, on whole bars
	mute := bare
	mute.Words = nil
	silent, _, err := looks.MakePlan(context.Background(), looks.PlanInput{Look: looks.Diagram, Title: "s", BPM: mute.BPM, Scenes: looks.FilmScenes(mute)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	quiet := Excerpts(silent, mute, 30)
	if len(quiet) == 0 || quiet[0].Why != ExcerptLoudest || quiet[0].FirstLine != "" || quiet[0].From < 115 {
		t.Fatalf("%+v", quiet)
	}
	bars := looks.Downbeats(mute.Beats, 0)
	for _, p := range quiet {
		on := func(t float64) bool {
			return t == 0 || t == mute.Duration || slices.ContainsFunc(bars, func(b float64) bool { return math.Abs(b-t) < 0.002 })
		}
		if !on(p.From) || !on(p.To) {
			t.Errorf("%+v is not on whole bars", p)
		}
		checkExcerpt(t, silent, mute, p.From, p.To)
	}
}

// A word heard may be given an end after that of the audio: no excerpt ends after the song.
func TestExcerpt_AWordPastTheEnd(t *testing.T) {
	plan, m := excerptSong(t)
	last := &m.Words[len(m.Words)-1]
	m.Duration = millis(last.End - 0.3)
	plan.Scenes[len(plan.Scenes)-1].End = m.Duration
	for _, p := range Excerpts(plan, m, 30) {
		if p.To > m.Duration {
			t.Errorf("%+v ends after the song, which lasts %.2f", p, m.Duration)
		}
	}
	if _, to, err := ExcerptPlace(plan, m, m.Duration-30, m.Duration); err != nil || to > m.Duration {
		t.Errorf("%.3f of %.3f %v", to, m.Duration, err)
	}
}
