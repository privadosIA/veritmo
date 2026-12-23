package story

import (
	"errors"
	"strings"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/project/importer/shotprompt"
)

// shotwrite.go: the check the shot prompt writer (assist.Assistant.WriteShotPrompt) puts its text through (openspec change assist-write-shot-prompt D1): the
// text is read with the reader and cut as the conversion cuts it, and what would stop the conversion, or would make it disagree with the text, is a problem.

// writerWarnings are the reader's warnings that are a fault in a text the assistant wrote: the blocks and the duration disagree, a timed line is outside its
// block, or there is a gap between blocks. Other warnings (a missing subject, extra text) are for the person to read.
var writerWarnings = []string{"the duration says", "does not fit block", "a gap of"}

// CheckShotText reads a shot prompt as the conversion does and says what is wrong with it: it must parse, its blocks must add up to its duration with no gap, and
// every line must fit a clip. A text with no problems converts with no blocking line.
func CheckShotText(text string) assist.ShotCheck {
	p, err := shotprompt.Parse(text)
	if err != nil {
		msg := strings.TrimPrefix(err.Error(), "shot prompt: ")
		if errors.Is(err, shotprompt.ErrNoSequence) {
			msg += ". The heading of the sequence must be spelled exactly SECUENCIA or SEQUENCE (not a mix of the two) on a line of its own, followed by the blocks `[a–b s]` and the timed lines `mm:ss — text`"
		}
		return assist.ShotCheck{Problems: []string{msg}}
	}
	out := assist.ShotCheck{Blocks: len(p.Blocks), Seconds: p.Duration}
	for _, w := range p.Warnings {
		for _, key := range writerWarnings {
			if strings.Contains(w, key) {
				out.Problems = append(out.Problems, w)
				break
			}
		}
	}
	if tooFast(p) {
		out.Problems = append(append(out.Problems, overlapProblem(p)), longLines(p)...)
		return out
	}
	spans := speechSpans(p)
	for i, b := range p.Blocks {
		_, blocking := shotCuts(b, spans, i+1)
		out.Problems = append(out.Problems, blocking...)
	}
	return out
}
