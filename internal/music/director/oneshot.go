package director

// oneshot.go: a piece is ONE continuous shot, so what is asked of the camera in its video prompt never includes cuts and never contradicts itself. A model
// writes "rapid cuts" for an energetic chorus and "handheld drift, no camera shake" in one breath; the video model cannot do the first (the piece is one
// clip) and is confused by the second. Veritmo takes those clauses out (a rule of its own, like the style suffix), so nothing is left for the person to fix.

import (
	"regexp"
	"strings"
)

var (
	// cutClause finds a clause that asks for a cut inside the piece.
	cutClause = regexp.MustCompile(`(?i)\b(rapid|quick|fast|jump|hard|snap|smash|match|whip)[ -]?cuts?\b|\bcuts?\s+(to|between|from)\b|\bmontage\b|\bsplit[- ]screen\b|\bcross[- ]?cut`)
	// stillClause finds a clause that says the camera does not move.
	stillClause = regexp.MustCompile(`(?i)\bno camera (movement|motion)\b|\bstatic (frame|camera|shot)\b|\bcamera (is )?static\b|\blocked[- ]off\b`)
	// noShakeClause finds a clause that says the camera does not shake.
	noShakeClause = regexp.MustCompile(`(?i)\bno camera shake\b|\bno (hand)?held shake\b`)
	// moveClause finds a clause in which the camera moves.
	moveClause = regexp.MustCompile(`(?i)\b(zoom\w*|push\w*|pull\w*|pan|pans|panning|tilt\w*|orbit\w*|track\w*|dolly\w*|crane|whip|handheld|glid\w*|sweep\w*|swoop\w*|drift\w*|shak\w*)\b`)
	// shakeClause finds a clause in which the camera shakes or is handheld.
	shakeClause = regexp.MustCompile(`(?i)\b(handheld|shak\w*|drift\w*)\b`)
)

// OneShot is a video prompt as a single shot: the clauses that ask for cuts are taken out, and so are the clauses that say the camera is still (or does not
// shake) when another clause moves (or shakes) it. A prompt with nothing to take out is returned as it is; one that would be left empty is too.
func OneShot(video string) string {
	video = strings.TrimSpace(video)
	var sentences []string
	for _, s := range regexp.MustCompile(`\.\s+`).Split(video, -1) {
		sentences = append(sentences, s)
	}
	type clause struct {
		text          string
		sentence      int
		cut, still    bool
		noShake, move bool
		shake         bool
	}
	var cl []clause
	for i, s := range sentences {
		for _, c := range regexp.MustCompile(`\s*[,;]\s*`).Split(s, -1) {
			if strings.TrimSpace(c) == "" {
				continue
			}
			cl = append(cl, clause{text: c, sentence: i, cut: cutClause.MatchString(c), still: stillClause.MatchString(c), noShake: noShakeClause.MatchString(c),
				move: moveClause.MatchString(c) && !stillClause.MatchString(c) && !noShakeClause.MatchString(c), shake: shakeClause.MatchString(c) && !noShakeClause.MatchString(c)})
		}
	}
	moves, shakes := false, false
	for _, c := range cl {
		if !c.cut {
			moves = moves || c.move
			shakes = shakes || c.shake
		}
	}
	var kept [][]string
	changed := false
	for _, c := range cl {
		drop := c.cut || (c.still && moves) || (c.noShake && shakes)
		if drop {
			changed = true
			continue
		}
		for len(kept) <= c.sentence {
			kept = append(kept, nil)
		}
		kept[c.sentence] = append(kept[c.sentence], strings.TrimRight(strings.TrimSpace(c.text), "."))
	}
	if !changed {
		return video
	}
	var out []string
	for _, k := range kept {
		if len(k) > 0 {
			out = append(out, strings.Join(k, ", "))
		}
	}
	res := strings.Join(out, ". ")
	if strings.TrimSpace(res) == "" {
		return video
	}
	if strings.HasSuffix(video, ".") && !strings.HasSuffix(res, ".") {
		res += "."
	}
	return res
}

// motionWords are the content words of a video prompt, as two video prompts are compared: the common words and the names of the cast are left out.
func motionWords(video string, t Treatment) map[string]bool {
	skip := map[string]bool{}
	for _, c := range t.Cast {
		for _, w := range words(c.Name) {
			skip[w] = true
		}
	}
	out := map[string]bool{}
	for _, w := range words(video) {
		w = strings.TrimSuffix(w, "'s")
		if stopWords[w] || skip[w] || len(w) < 3 {
			continue
		}
		out[w] = true
	}
	return out
}

// similarMotionJaccard is how much of their words two video prompts share to be the same movement. It is lower than for pictures: video prompts are short
// and made of the same few words, so a copy changes only the subject.
const similarMotionJaccard = 0.65

// similarMotion says whether two pieces are asked for the same movement.
func similarMotion(a, b picture) bool {
	return len(a.Motion) >= 4 && len(b.Motion) >= 4 && jaccard(a.Motion, b.Motion) >= similarMotionJaccard
}
