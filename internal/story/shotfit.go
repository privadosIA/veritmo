package story

// shotfit.go: a take in which more is said than the video model can say in its time (openspec change shot-prompt-from-video). The text is never changed: with
// FitStretch the take lasts longer and its lines are spread; without it the conversion says how long it would last.

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"veritmo/internal/project/importer/shotprompt"
)

// FitStretch is the value of ShotOptions.Fit that lengthens a take so that no line steps on the next.
const FitStretch = "stretch"

// overlapMark is how the problem of lines that step on each other starts.
const overlapMark = "the lines overlap"

// stretchShot is the prompt with every line after the one before has ended and every block after its last line: each time is the one written or, if something
// before it runs late, later. The prompt given is not changed.
func stretchShot(p *shotprompt.Prompt) *shotprompt.Prompt {
	up := func(v float64) float64 { return math.Ceil(v*100-1e-6) / 100 }
	out := *p
	out.Blocks = make([]shotprompt.Block, len(p.Blocks))
	cursor, said, late := 0.0, 0.0, 0.0 // the last event, where the last line ends, how late the last block ended
	for i, b := range p.Blocks {
		nb := b
		nb.Start = up(b.Start + late)
		cursor = max(cursor, nb.Start)
		nb.Events = slices.Clone(b.Events)
		slices.SortStableFunc(nb.Events, func(x, y shotprompt.Event) int { return cmp.Compare(x.At, y.At) })
		for j := range nb.Events {
			e := &nb.Events[j]
			at := max(e.At, cursor)
			if e.Kind != shotprompt.Action {
				at = up(max(at, said))
				said = at + spokenSeconds(e.Text)
			}
			e.At, cursor = at, at
		}
		nb.End = up(max(b.End, said, cursor))
		late = nb.End - b.End
		out.Blocks[i] = nb
	}
	if n := len(out.Blocks); n > 0 {
		out.Duration = up(p.Duration + out.Blocks[n-1].End - p.Blocks[n-1].End)
	}
	return &out
}

// tooFast says the take has lines that step on each other: more words than the breath after a line can hide, or a run of lines no clip can be cut in.
func tooFast(p *shotprompt.Prompt) bool {
	spans := speechSpans(p)
	slices.SortStableFunc(spans, func(x, y span) int { return cmp.Compare(x.start, y.start) })
	for i := 1; i < len(spans); i++ {
		if spans[i].start < spans[i-1].end-modelSpeechTail-1e-6 {
			return true
		}
	}
	for i, b := range p.Blocks {
		if _, blocking := shotCuts(b, spans, i+1); len(blocking) > 0 {
			return stretchShot(p).Duration > p.Duration+0.5
		}
	}
	return false
}

// overlapProblem says how long a take whose lines step on each other would last stretched.
func overlapProblem(p *shotprompt.Prompt) string {
	return fmt.Sprintf("%s: more is said than the video model says in that time (about %g words a second); with fit \"%s\" the take lasts about %.0f s instead of %.0f s, "+
		"with the same words", overlapMark, shotWordsPerSecond, FitStretch, math.Ceil(stretchShot(p).Duration), p.Duration)
}

// longLines are the lines no clip holds, stretched or not.
func longLines(p *shotprompt.Prompt) (out []string) {
	for i, b := range p.Blocks {
		for _, e := range b.Events {
			if s := spokenSeconds(e.Text); e.Kind != shotprompt.Action && s > ShotClipSeconds+1e-6 {
				out = append(out, fmt.Sprintf("block %d: the line «%s» takes about %.1f s and no clip holds more than %.1f s: shorten it or split it in two lines", i+1, e.Text, s, ShotClipSeconds))
			}
		}
	}
	return out
}
