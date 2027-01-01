package looks

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"veritmo/internal/music/songmap"
)

// The lengths of a scene, in seconds: one line of the lyric, or two when alone it would be too short, never longer than the longest.
const (
	minScene = 2.5
	maxScene = 8.0
	// a part where nobody sings for this long has scenes of its own
	silence = 3.0
)

// FilmScene is one scene of the film of a whole song: when it is and what is sung in it.
type FilmScene struct {
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Section string  `json:"section,omitempty"`
	Lines   []Line  `json:"lines,omitempty"`
	// Repeats is the number (from 0) of the scene that sang these lines the first time, in a chorus that comes back; -1 for a scene of its own.
	Repeats int `json:"repeats"`
}

// Text is what is sung in the scene.
func (s FilmScene) Text() string {
	var out []string
	for _, l := range s.Lines {
		for _, w := range l.Words {
			out = append(out, w.Text)
		}
	}
	return strings.Join(out, " ")
}

type span struct {
	words      []Word
	start, end float64
	line       int // the number of the line in the lyric
}

// FilmScenes cuts a song into the scenes of its film, one after another from the first second to the last, on the beat.
func FilmScenes(m songmap.Map) []FilmScene {
	if m.Duration <= 0 {
		return nil
	}
	lines := sungLines(m)
	// each line that is sung is a scene, and what nobody sings goes between them
	var blocks []span
	for _, l := range lines {
		if sung(l) && heardOf(m, l) {
			blocks = append(blocks, l)
		}
	}
	var cuts []FilmScene
	at := 0.0
	quiet := func(until float64) { // scenes with no words from `at` to `until`
		for until-at > maxScene {
			to := onBeat(m, at+maxScene*0.75, at+minScene, at+maxScene)
			cuts = append(cuts, FilmScene{Start: at, End: to})
			at = to
		}
		if until-at > 0.01 {
			cuts = append(cuts, FilmScene{Start: at, End: until})
			at = until
		}
	}
	for i, b := range blocks {
		// the scene begins on the beat just before its first word, never while the line before is still sung
		lo := b.start - 1.2
		if i > 0 {
			lo = max(lo, blocks[i-1].end-0.1)
		}
		begin := onBeat(m, b.start-0.1, lo, b.start-0.05)
		if begin > b.start-0.05 || begin < lo {
			begin = max(lo, b.start-0.15)
		}
		if i == 0 && begin < minScene {
			begin = 0
		}
		if begin-at >= silence {
			quiet(begin)
		} else if n := len(cuts); n > 0 {
			cuts[n-1].End, at = begin, begin
		}
		// and ends where the next begins, or, before a silence, on the beat after its last word
		end := m.Duration
		if i+1 < len(blocks) {
			end = blocks[i+1].start - 0.15
		}
		if end-b.end >= silence+1 {
			end = onBeat(m, b.end+0.8, b.end+0.3, b.end+2)
		}
		cuts = append(cuts, FilmScene{Start: at, End: max(end, at+0.5), Lines: []Line{{Words: b.words}}})
		at = cuts[len(cuts)-1].End
	}
	switch n := len(cuts); {
	case n == 0 || m.Duration-at >= minScene:
		quiet(m.Duration)
	default:
		cuts[n-1].End = m.Duration
	}
	cuts = long(m, cuts)
	first := map[string]int{}
	for i := range cuts {
		c := &cuts[i]
		c.Start, c.End = cent(c.Start), cent(c.End)
		c.Repeats = -1
		from := c.Start + (c.End-c.Start)/2
		for _, s := range m.Sections {
			if from >= s.Start && from < s.End {
				c.Section = s.Tag
			}
		}
		if len(c.Lines) == 0 || !chorus(c.Section) {
			continue
		}
		key := strings.Join(plainWords(c.Text()), " ")
		if k, ok := first[key]; !ok {
			first[key] = i
		} else {
			c.Repeats = k
		}
	}
	return cuts
}

func sungLines(m songmap.Map) []span {
	var out []span
	last := math.MinInt
	for _, w := range m.Words {
		word := Word{Text: w.Text, Start: w.Start, End: w.End}
		if w.Line != last || len(out) == 0 {
			out = append(out, span{start: w.Start, line: w.Line})
			last = w.Line
		}
		l := &out[len(out)-1]
		l.words, l.end = append(l.words, word), w.End
	}
	return out
}

// heardShare is the least part of the words of a line that must have been heard for the line to be taken as sung there.
const heardShare = 0.34

// heardAny says whether the words of the map come from listening to the song at all.
func heardAny(m songmap.Map) bool {
	return slices.ContainsFunc(m.Words, func(w songmap.Word) bool { return w.Heard })
}

// heardOf says whether a line is heard where the map puts it. With a song nobody listened to, every line is taken as sung.
func heardOf(m songmap.Map, l span) bool {
	if !heardAny(m) {
		return true
	}
	heard, all := 0, 0
	for _, w := range m.Words {
		if w.Line == l.line {
			all++
			if w.Heard {
				heard++
			}
		}
	}
	return float64(heard) >= heardShare*float64(all)
}

// Unsung are the lines of the lyric that are not heard where they should be sung, as written: the film does not show them, and whoever asked
// for it is told.
func Unsung(m songmap.Map) []string {
	var out []string
	for _, l := range sungLines(m) {
		if sung(l) && heardOf(m, l) {
			continue
		}
		var words []string
		for _, w := range l.words {
			words = append(words, w.Text)
		}
		if text := strings.Join(words, " "); sungText(text) {
			out = append(out, text)
		}
	}
	return out
}

// sungText says whether a text has words that are sung, and is not only a tag.
func sungText(text string) bool {
	for _, p := range plainWords(text) {
		if !tagWords[p] && strings.TrimLeft(p, "0123456789") != "" {
			return true
		}
	}
	return false
}

// tagWords are the words a part of a song is named with: a line of nothing else is a tag written without its brackets.
var tagWords = map[string]bool{"verse": true, "chorus": true, "bridge": true, "intro": true, "outro": true, "solo": true, "hook": true, "pre-chorus": true,
	"verso": true, "estrofa": true, "estribillo": true, "coro": true, "puente": true, "pre-estribillo": true, "final": true}

// sung says whether a line is sung: not a tag, and not written words the song never reaches, which the map leaves crammed one on another.
func sung(l span) bool {
	words := 0
	for _, w := range l.words {
		for _, p := range plainWords(w.Text) {
			if !tagWords[p] && strings.TrimLeft(p, "0123456789") != "" {
				words++
			}
		}
	}
	return words > 0 && l.end-l.start >= 0.12*float64(len(l.words)) && !crammed(l)
}

// crammed says whether most words of a line last nothing: the aligner had nowhere to put them, as happens with a line that is not sung there.
func crammed(l span) bool {
	short := 0
	for _, w := range l.words {
		if w.End-w.Start < 0.1 {
			short++
		}
	}
	return len(l.words) >= 4 && short*3 >= len(l.words)*2
}

// long cuts off what nobody sings after a line in a scene longer than the longest: a line is never cut in two.
func long(m songmap.Map, cuts []FilmScene) []FilmScene {
	var out []FilmScene
	for _, c := range cuts {
		if len(c.Lines) > 0 && c.End-c.Start > maxScene+0.5 {
			words := c.Lines[0].Words
			last := words[len(words)-1].End
			if c.End-last >= minScene+0.5 {
				to := onBeat(m, last+0.6, last+0.3, c.End-minScene)
				out = append(out, FilmScene{Start: c.Start, End: to, Lines: c.Lines})
				c = FilmScene{Start: to, End: c.End}
			}
		}
		out = append(out, c)
	}
	return short(out)
}

// short joins to a neighbour what is too short to be seen, when only one of the two has a line: a scene never holds two.
func short(cuts []FilmScene) []FilmScene {
	for i := 0; i < len(cuts); i++ {
		c := cuts[i]
		if len(cuts) < 2 || c.End-c.Start >= minScene-0.5 {
			continue
		}
		j := i - 1
		if i == 0 || i+1 < len(cuts) && cuts[i+1].End-cuts[i+1].Start < cuts[j].End-cuts[j].Start {
			j = i + 1
		}
		a, b := cuts[min(i, j)], cuts[max(i, j)]
		if len(a.Lines) > 0 && len(b.Lines) > 0 {
			continue
		}
		a.End = b.End
		a.Lines = append(append([]Line(nil), a.Lines...), b.Lines...)
		cuts = slices.Replace(cuts, min(i, j), max(i, j)+1, a)
		i = max(min(i, j)-1, -1)
	}
	return cuts
}

// onBeat is the beat between lo and hi nearest to at; at itself, kept between them, when there is none.
func onBeat(m songmap.Map, at, lo, hi float64) float64 {
	best, dist := math.Max(lo, math.Min(at, hi)), math.Inf(1)
	for _, b := range m.Beats {
		if d := math.Abs(b - at); b >= lo && b <= hi && d < dist {
			best, dist = b, d
		}
	}
	return best
}

func cent(t float64) float64 { return math.Round(t*100) / 100 }

func chorus(tag string) bool {
	t := strings.ToLower(tag)
	return (strings.Contains(t, "chorus") || strings.Contains(t, "estribillo")) && !strings.Contains(t, "pre")
}

// IsChorus says whether a section tag names a chorus.
func IsChorus(tag string) bool { return chorus(tag) }

// PlainWords are the words of a text as they are compared: lower case, without punctuation.
func PlainWords(text string) []string { return plainWords(text) }

// plainWords are the words of a text as they are compared: lower case, without punctuation.
func plainWords(text string) []string {
	var out []string
	for _, f := range strings.Fields(strings.ReplaceAll(text, "’", "'")) {
		if w := strings.ToLower(strings.TrimFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })); w != "" {
			out = append(out, w)
		}
	}
	return out
}
