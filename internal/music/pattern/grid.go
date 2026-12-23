// Package pattern lays the step patterns of a song on its beat grid (openspec change add-song-patterns, design D3): where each step falls in the song, and
// which hits a pattern plays between two bars. It is pure arithmetic over a list of beat times; the audio is placed by the render (render.go).
package pattern

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"veritmo/internal/project/config"
)

// BeatsPerBar is the length of a bar. The songs of the studio are in four, and the grid has no other meter: the first beat of the song is the first of bar 1.
const BeatsPerBar = 4

// ErrNoGrid is returned when the song has neither beats nor a tempo to lay a pattern on.
var ErrNoGrid = errors.New("the song has no beats and no tempo (BPM) to lay a pattern on")

// The sources of a grid.
const (
	SourceDrums = "drums" // the attacks of the song's drums part: its tempo and its first bar on the kick (FitDrums)
	SourceBeats = "beats" // the beats followed in the audio of the song
	SourceBPM   = "bpm"   // a steady tempo from the first beat
)

// Grid is where the beats of a song fall. With two or more Beats they are the beats as followed in the audio (a song that drifts keeps its pattern on its
// beat); otherwise a steady BPM from Phase (the second of the first beat) is used.
type Grid struct {
	Beats []float64
	BPM   float64
	Phase float64
	// Seconds is how long the song lasts (set by whoever built the grid from its audio; 0 when unknown).
	Seconds float64
	// Kind says where the grid came from when the builder knows (SourceDrums); empty it is worked out from the fields.
	Kind string
}

// Source says what the grid is made from.
func (g Grid) Source() string {
	if g.Kind != "" {
		return g.Kind
	}
	if len(g.Beats) >= 2 {
		return SourceBeats
	}
	return SourceBPM
}

// Check says whether the grid can hold a pattern.
func (g Grid) Check() error {
	if len(g.Beats) >= 2 || g.BPM > 0 {
		return nil
	}
	return ErrNoGrid
}

// BeatTime is the second of beat position b, counted from 0 at the first beat; a fraction is between two beats and is interpolated in a straight line. After the
// last beat the grid goes on at the pace of its last interval, and before the first (never asked for in practice) at the pace of the first.
func (g Grid) BeatTime(b float64) float64 {
	n := len(g.Beats)
	if n >= 2 {
		switch {
		case b <= 0:
			return g.Beats[0] + b*(g.Beats[1]-g.Beats[0])
		case b >= float64(n-1):
			return g.Beats[n-1] + (b-float64(n-1))*(g.Beats[n-1]-g.Beats[n-2])
		}
		i := int(math.Floor(b))
		return g.Beats[i] + (b-float64(i))*(g.Beats[i+1]-g.Beats[i])
	}
	if g.BPM > 0 {
		return g.Phase + b*60/g.BPM
	}
	return math.NaN()
}

// BarBeat is the beat position where bar (counted from 1) starts.
func BarBeat(bar int) float64 { return float64(bar-1) * BeatsPerBar }

// BarTime is the second where a bar starts.
func (g Grid) BarTime(bar int) float64 { return g.BeatTime(BarBeat(bar)) }

// Hit is one sound played at a second: the row of the pattern it comes from and how hard.
type Hit struct {
	At       float64
	Row      int
	Velocity float64
}

// Step is where a step of the pattern falls: its bar and its place in it.
type Step struct {
	Bar  int     `json:"bar"`
	Step int     `json:"step"` // 1-based, in the pattern
	At   float64 `json:"at"`
}

// slot is where one step of the pattern falls: its bar, its place in the pattern and the beats (of the grid) it starts at, with the offset applied.
type slot struct {
	bar, step int
	beat      float64
	// ok is false for a step that falls after the last bar.
}

// place walks the steps of the pattern from its first bar to where its last bar ends: the pattern starts at from_bar and begins again when its steps run out; a
// step is p.GridStepBeats long (the tempo ratio makes it shorter or longer) and the offset in steps moves every one of them, so they keep their spacing. The last
// step is the last that starts before to_bar (before the offset: the offset moves the pattern, not the bars it fills).
func place(p config.Pattern, f func(s slot, stepBeats float64)) {
	sb := p.GridStepBeats()
	start, end := BarBeat(p.FromBar), BarBeat(p.ToBar)
	for k := 0; ; k++ {
		b := start + float64(k)*sb
		if b >= end-1e-9 {
			break
		}
		f(slot{bar: p.FromBar + int(math.Floor((b-start+1e-9)/BeatsPerBar)), step: k%p.Steps + 1, beat: b + p.OffsetSteps*sb}, sb)
	}
}

// timeOf is the second a beat position falls at, with the offset in milliseconds.
func timeOf(g Grid, p config.Pattern, beat float64) float64 {
	return g.BeatTime(beat) + p.OffsetMS/1000
}

// Steps lists where every step of the pattern falls between its bars, repeating the pattern to fill them.
func Steps(p config.Pattern, g Grid) ([]Step, error) {
	if err := g.Check(); err != nil {
		return nil, err
	}
	var out []Step
	place(p, func(s slot, _ float64) {
		out = append(out, Step{Bar: s.bar, Step: s.step, At: round3(timeOf(g, p, s.beat))})
	})
	return out, nil
}

// Hits lists what the pattern plays, by time. A cell that is on plays at its step; with a repeat of n it plays n times, evenly spaced in the step. A muted row
// plays nothing, and with any row soloed only the soloed rows play. A velocity of 0 plays nothing.
func Hits(p config.Pattern, g Grid) ([]Hit, error) {
	if err := g.Check(); err != nil {
		return nil, err
	}
	solo := false
	for _, r := range p.Rows {
		solo = solo || r.Solo
	}
	var out []Hit
	place(p, func(s slot, sb float64) {
		i := s.step - 1
		for ri, r := range p.Rows {
			if r.Mute || (solo && !r.Solo) || i >= len(r.Cells) {
				continue
			}
			c := r.Cells[i]
			if !c.On || c.VelocityOf() <= 0 {
				continue
			}
			n := c.RepeatOf()
			for j := 0; j < n; j++ {
				out = append(out, Hit{At: timeOf(g, p, s.beat+float64(j)*sb/float64(n)), Row: ri, Velocity: c.VelocityOf()})
			}
		}
	})
	sort.SliceStable(out, func(a, b int) bool { return out[a].At < out[b].At })
	return out, nil
}

// Describe is a line for the person: "16 steps of 1/16 over bars 9 to 17 (8 bars)".
func Describe(p config.Pattern) string {
	return fmt.Sprintf("%d steps of %s over bars %d to %d (%d bars)", p.Steps, p.ResolvedStep(), p.FromBar, p.ToBar, p.ToBar-p.FromBar)
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
