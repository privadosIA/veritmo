package musicmotion

// excerpt.go: a part of a film made a film of its own (add-vertical-films D5): where its song may be cut without cutting a word, the plan and
// the song map of that part moved to start at 0, and the parts worth proposing.

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/music/songmap"
)

const (
	// ExcerptShortest is the shortest an excerpt may be, in seconds.
	ExcerptShortest = 15.0
	// ExcerptLongest is the longest, in seconds.
	ExcerptLongest = 60.0
	// ExcerptFadeIn is how the sound of an excerpt comes in, in seconds; it goes out in ExcerptFadeOut, less when a word ends closer to the cut.
	ExcerptFadeIn = 0.01
	// ExcerptFadeOut is the longest the sound of an excerpt takes to go out, in seconds.
	ExcerptFadeOut = 0.5
	excerptReach   = 1.5 // how far what is asked may be moved to a good place
	excerptSliver  = 1.5 // what is left of a scene under this goes to its neighbour
)

// Why an excerpt cannot be cut as asked.
const (
	ReasonExcerptLength    = "excerpt_length"
	ReasonExcerptOutOfSong = "excerpt_out_of_song"
	ReasonExcerptNoPlace   = "excerpt_no_place"
)

// Why a part of a film is proposed.
const (
	ExcerptChorus   = "chorus"
	ExcerptRepeated = "repeated"
	ExcerptLoudest  = "loudest"
	ExcerptStart    = "start"
)

// CutError says why an excerpt cannot be cut: a code, the figures of the message and the message.
type CutError struct {
	Reason  string
	Values  map[string]any
	Message string
}

func (e *CutError) Error() string { return e.Message }

// singing is a stretch of the song somebody sings: a whole line the film reads, or a word heard outside them.
type singing struct {
	start, end float64
	line       bool
	text       string
}

// excerptEnd is a place where an excerpt may end: from, where what it closes is over, and at, with the room the sound has to go out.
type excerptEnd struct{ from, at float64 }

type cutting struct {
	m     songmap.Map
	spans []singing // in the order they begin
}

func cuttingOf(plan looks.Plan, m songmap.Map) cutting {
	read := map[float64]bool{}
	for _, s := range plan.Scenes {
		for _, l := range s.Lines {
			for _, w := range l.Words {
				read[w.Start] = true
			}
		}
	}
	shown := map[int]bool{}
	for _, w := range m.Words {
		if read[w.Start] {
			shown[w.Line] = true
		}
	}
	c := cutting{m: m}
	at := map[int]int{}
	for _, w := range m.Words {
		switch i, ok := at[w.Line]; {
		case shown[w.Line] && ok:
			s := &c.spans[i]
			s.start, s.end, s.text = min(s.start, w.Start), max(s.end, w.End), s.text+" "+w.Text
		case shown[w.Line]:
			at[w.Line] = len(c.spans)
			c.spans = append(c.spans, singing{start: w.Start, end: w.End, line: true, text: w.Text})
		case w.Heard:
			c.spans = append(c.spans, singing{start: w.Start, end: w.End})
		}
	}
	for i := range c.spans { // a word heard may be given an end after that of the audio
		c.spans[i].end = min(c.spans[i].end, m.Duration)
	}
	slices.SortStableFunc(c.spans, func(a, b singing) int { return cmp.Compare(a.start, b.start) })
	return c
}

// quiet says whether nobody is in the middle of a line or of a word at t.
func (c cutting) quiet(t float64) bool {
	return !slices.ContainsFunc(c.spans, func(s singing) bool { return t > s.start+0.005 && t < s.end-0.005 })
}

// bars are the beats of the song that start a bar and where nobody sings; with every, all the beats where nobody sings.
func (c cutting) bars(every bool) []float64 {
	var out []float64
	for i, b := range c.m.Beats {
		if (every || (i+c.m.BeatBase)%4 == 0) && b >= 0 && b <= c.m.Duration && c.quiet(b) {
			out = append(out, b)
		}
	}
	return out
}

// starts are the places an excerpt may begin: the start of the song, the beat before the first word of each line (or where the one before
// ends, when that is later) and, where nobody sings, each bar.
func (c cutting) starts() []float64 {
	out, before := []float64{0}, 0.0
	for _, s := range c.spans {
		if s.line {
			at := 0.0
			for _, b := range c.m.Beats {
				if b <= s.start-0.01 && b > at {
					at = b
				}
			}
			if at = max(at, before); at <= s.start && c.quiet(at) {
				out = append(out, at)
			}
		}
		before = max(before, s.end)
	}
	return append(out, c.bars(false)...)
}

// ends are the places an excerpt may end: when the last word of a line has ended, where nobody sings at each bar, and the end of the song.
func (c cutting) ends() []excerptEnd {
	var out []excerptEnd
	for _, s := range c.spans {
		if !s.line || !c.quiet(s.end) {
			continue
		}
		at := min(s.end+ExcerptFadeOut, c.m.Duration)
		for _, next := range c.spans {
			if next.start >= s.end-0.005 {
				at = min(at, next.start)
				break
			}
		}
		out = append(out, excerptEnd{s.end, max(at, s.end)})
	}
	for _, b := range c.bars(false) {
		out = append(out, excerptEnd{b, b})
	}
	return append(out, excerptEnd{c.m.Duration, c.m.Duration})
}

// away is how far t is from a place to end.
func (e excerptEnd) away(t float64) float64 { return max(e.from-t, t-e.at, 0) }

// around are the places closest to t on each side, absent where there is none.
func around(places []float64, t float64, keys [2]string, into map[string]any) {
	before, after := math.Inf(-1), math.Inf(1)
	for _, p := range places {
		if p <= t {
			before = max(before, p)
		}
		if p >= t {
			after = min(after, p)
		}
	}
	if !math.IsInf(before, 0) {
		into[keys[0]] = millis(before)
	}
	if !math.IsInf(after, 0) {
		into[keys[1]] = millis(after)
	}
}

func millis(t float64) float64 { return math.Round(t*1000) / 1000 }

// ExcerptPlace is where an excerpt asked from a second to another is cut: what is asked moved to the nearest good place, at most 1.5 s away.
// A good place cuts no word: it is on the beat before a line or after its last word, or on a bar where nobody sings.
func ExcerptPlace(plan looks.Plan, m songmap.Map, from, to float64) (float64, float64, error) {
	refuse := func(reason string, values map[string]any, format string, a ...any) (float64, float64, error) {
		return 0, 0, &CutError{Reason: reason, Values: values, Message: fmt.Sprintf(format, a...)}
	}
	if !(from >= 0 && to > from && from < m.Duration && to <= m.Duration+excerptReach) { // also refuses what is not a number
		return refuse(ReasonExcerptOutOfSong, map[string]any{"from": from, "to": to, "duration": m.Duration},
			"an excerpt from %.1f s to %.1f s is not inside the song, which lasts %.1f s", from, to, m.Duration)
	}
	to = min(to, m.Duration)
	length := map[string]any{"min": ExcerptShortest, "max": ExcerptLongest, "seconds": millis(to - from)}
	if to-from < ExcerptShortest-0.001 || to-from > ExcerptLongest+0.001 {
		return refuse(ReasonExcerptLength, length, "an excerpt lasts from %g to %g seconds, not %.1f", ExcerptShortest, ExcerptLongest, to-from)
	}
	c := cuttingOf(plan, m)
	starts, ends, beats := c.starts(), c.ends(), c.bars(true)
	var froms []float64
	var tos []excerptEnd
	best, a, b := math.Inf(1), 0.0, 0.0
	// with no pair of lines and bars that serves, a beat where nobody sings cuts no word either: a slow song has bars far apart
	for _, every := range []bool{false, true} {
		froms, tos = nil, nil
		for _, p := range slices.Concat(starts, beats) {
			// a place asked for as it is stays, whatever it is
			if d := math.Abs(p - from); d <= excerptReach+1e-9 && (every || d <= 0.001 || slices.Contains(starts, p)) {
				froms = append(froms, p)
			}
		}
		for _, e := range ends {
			if e.away(to) <= excerptReach+1e-9 {
				tos = append(tos, e)
			}
		}
		for _, p := range beats {
			if d := math.Abs(p - to); d <= excerptReach+1e-9 && (every || d <= 0.001) {
				tos = append(tos, excerptEnd{p, p})
			}
		}
		for _, f := range froms {
			for _, e := range tos {
				if n := e.at - f; n < ExcerptShortest-0.001 || n > ExcerptLongest+0.001 {
					continue
				}
				if d := math.Abs(f-from) + e.away(to) + math.Abs(e.at-to)/100; d < best {
					best, a, b = d, f, e.at
				}
			}
		}
		if !math.IsInf(best, 1) {
			return millis(a), millis(b), nil
		}
	}
	if len(froms) > 0 && len(tos) > 0 { // there are places, but none leaves a length that can be
		return refuse(ReasonExcerptLength, length, "cut where the song allows, the excerpt would not last from %g to %g seconds", ExcerptShortest, ExcerptLongest)
	}
	values := map[string]any{}
	if len(froms) == 0 {
		around(starts, from, [2]string{"from_before", "from_after"}, values)
	}
	if len(tos) == 0 {
		var at []float64
		for _, e := range ends {
			at = append(at, e.at)
		}
		around(at, to, [2]string{"to_before", "to_after"}, values)
	}
	return refuse(ReasonExcerptNoPlace, values, "no place to cut is within %g s of what was asked without cutting a line: ask for one of the nearest ones", excerptReach)
}

// ExcerptOut is how long the sound of an excerpt that ends at to takes to go out: half a second, less when a word ends closer to the cut.
func ExcerptOut(plan looks.Plan, m songmap.Map, to float64) float64 {
	last := 0.0
	for _, s := range cuttingOf(plan, m).spans {
		if s.end <= to+0.005 {
			last = max(last, s.end)
		}
	}
	return millis(min(ExcerptFadeOut, max(to-last, 0.05)))
}

// Excerpt is the plan and the song map of the part of a film from a second to another, both moved to start at 0. The bounds are those
// ExcerptPlace gives: no line is on both sides of one.
func Excerpt(plan looks.Plan, m songmap.Map, from, to float64) (looks.Plan, songmap.Map) {
	cut := songmap.Slice(m, from, to)
	cut.WordsEstimated = m.WordsEstimated
	shift := func(t float64) float64 { return millis(t - from) }
	type scene struct {
		looks.PlanScene
		was int
	}
	var scenes []scene
	for i, s := range plan.Scenes {
		if s.End <= from+0.001 || s.Start >= to-0.001 {
			continue
		}
		one := scene{PlanScene: s, was: i}
		one.Start, one.End = shift(max(s.Start, from)), shift(min(s.End, to))
		one.Lines = nil
		for _, l := range s.Lines {
			var words []looks.Word
			for _, w := range l.Words {
				if w.Start >= from-1e-9 && w.Start < to {
					words = append(words, looks.Word{Text: w.Text, Start: shift(w.Start), End: shift(min(w.End, to))})
				}
			}
			if len(words) > 0 {
				one.Lines = append(one.Lines, looks.Line{Words: words})
			}
		}
		if len(one.Lines) == 0 && len(s.Lines) > 0 { // its line is outside: there is no time for a text nor a word of it
			one.Says, one.Word = nil, ""
		}
		scenes = append(scenes, one)
	}
	// what is left of the first and the last scene, when it is little, goes to its neighbour; with words on both sides it stays
	merge := func(a, b int, keepSliver bool) {
		sliver, other := scenes[a], scenes[b]
		if keepSliver {
			sliver, other = other, sliver
		}
		switch first, second := scenes[min(a, b)], scenes[max(a, b)]; {
		case len(scenes[a].Lines) == 0:
			other = scenes[b]
			other.Start, other.End = first.Start, second.End
		case len(scenes[b].Lines) == 0:
			other = scenes[a]
			other.Start, other.End, other.Join = first.Start, second.End, second.Join
		default:
			return
		}
		scenes = slices.Replace(scenes, min(a, b), max(a, b)+1, other)
	}
	if len(scenes) > 1 && scenes[0].End-scenes[0].Start < excerptSliver {
		merge(0, 1, false)
	}
	if n := len(scenes); n > 1 && scenes[n-1].End-scenes[n-1].Start < excerptSliver {
		merge(n-1, n-2, false)
	}
	out := plan
	out.Scenes = make([]looks.PlanScene, len(scenes))
	now := map[int]int{}
	for i, s := range scenes {
		now[s.was] = i
	}
	for i, s := range scenes {
		one := s.PlanScene
		if k, ok := now[one.Repeats]; ok && one.Repeats >= 0 && k < i {
			one.Repeats = k
		} else {
			one.Repeats = -1
		}
		out.Scenes[i] = one
	}
	if n := len(out.Scenes); n > 0 {
		out.Scenes[0].Start, out.Scenes[n-1].End = 0, cut.Duration
		for i := 1; i < n; i++ {
			out.Scenes[i].Start = out.Scenes[i-1].End
			// two scenes that were not one after the other may have the same shot
			if out.Scenes[i].Shot != out.Scenes[i-1].Shot {
				continue
			}
			for _, shot := range looks.Shots {
				if shot != out.Scenes[i-1].Shot && (i+1 == n || shot != out.Scenes[i+1].Shot) {
					out.Scenes[i].Shot = shot
					break
				}
			}
		}
	}
	out.Unsung = looks.Unsung(cut)
	out.CarryMoves(nil, plan)
	return out, cut
}

// ExcerptLyrics is the lyric of an excerpt as written: a line of its map on each, under the tag of its part.
func ExcerptLyrics(m songmap.Map) string {
	var b strings.Builder
	line, tag := math.MinInt, ""
	for _, w := range m.Words {
		if w.Line == line {
			b.WriteString(" " + w.Text)
			continue
		}
		if line != math.MinInt {
			b.WriteString("\n")
		}
		line = w.Line
		for _, s := range m.Sections {
			if w.Start >= s.Start && w.Start < s.End && s.Tag != tag {
				tag = s.Tag
				b.WriteString("[" + tag + "]\n")
			}
		}
		b.WriteString(w.Text)
	}
	return b.String()
}

// Proposed is a part of a film worth making an excerpt of.
type Proposed struct {
	From      float64 `json:"from"`
	To        float64 `json:"to"`
	Why       string  `json:"why"`
	FirstLine string  `json:"first_line,omitempty"`
}

// Excerpts are up to three parts of a film of about the seconds asked, best first: its chorus, or the lines sung again when the song has no
// parts, the loudest stretch and the beginning. No two share more than half.
func Excerpts(plan looks.Plan, m songmap.Map, seconds float64) []Proposed {
	length := min(seconds, m.Duration)
	if length < ExcerptShortest {
		return []Proposed{}
	}
	c := cuttingOf(plan, m)
	ends := c.ends()
	var all []Proposed // one for each place to begin, in order
	starts := c.starts()
	slices.Sort(starts)
	for _, from := range slices.Compact(starts) {
		best, to := math.Inf(1), 0.0
		for _, e := range ends {
			if n := e.at - from; n >= ExcerptShortest-0.001 && n <= ExcerptLongest+0.001 && math.Abs(n-length) < best {
				best, to = math.Abs(n-length), e.at
			}
		}
		if math.IsInf(best, 1) || best > length/3 {
			continue
		}
		p := Proposed{From: millis(from), To: millis(to)}
		for _, s := range c.spans {
			if s.line && s.start >= from-0.005 && s.end <= to+0.005 {
				p.FirstLine = s.text
				break
			}
		}
		all = append(all, p)
	}
	if len(all) == 0 {
		return []Proposed{}
	}
	out := []Proposed{}
	add := func(p Proposed, why string) {
		p.Why = why
		shares := func(q Proposed) bool {
			return min(p.To, q.To)-max(p.From, q.From) > min(p.To-p.From, q.To-q.From)/2
		}
		if len(out) < 3 && !slices.ContainsFunc(out, shares) {
			out = append(out, p)
		}
	}
	var choruses []Proposed
	for _, s := range m.Sections {
		if looks.IsChorus(s.Tag) {
			p := slices.MinFunc(all, func(a, b Proposed) int {
				return cmp.Compare(math.Abs(a.From-s.Start), math.Abs(b.From-s.Start))
			})
			// it ends where the chorus ends, when that is about as long as what is asked
			near := 2 * excerptReach
			for _, e := range ends {
				n := e.at - p.From
				if d := math.Abs(e.at - s.End); d < near && n >= ExcerptShortest && n <= ExcerptLongest && math.Abs(n-length) <= length/3 {
					near, p.To = d, millis(e.at)
				}
			}
			choruses = append(choruses, p)
		}
	}
	best := func(why string, score func(Proposed) float64) {
		top, at := 0.0, -1
		for i, p := range all {
			if v := score(p); v > top {
				top, at = v, i
			}
		}
		if at >= 0 {
			add(all[at], why)
		}
	}
	if len(choruses) > 0 {
		add(choruses[0], ExcerptChorus)
	} else {
		times := map[string]int{}
		key := func(s singing) string { return strings.Join(looks.PlainWords(s.text), " ") }
		for _, s := range c.spans {
			if s.line {
				times[key(s)]++
			}
		}
		best(ExcerptRepeated, func(p Proposed) float64 {
			n := 0
			for _, s := range c.spans {
				if s.line && times[key(s)] > 1 && s.start >= p.From-0.005 && s.end <= p.To+0.005 {
					n += len(strings.Fields(s.text))
				}
			}
			return float64(n)
		})
	}
	if m.LoudnessHop > 0 {
		best(ExcerptLoudest, func(p Proposed) float64 {
			a, b := int(p.From/m.LoudnessHop), min(int(p.To/m.LoudnessHop), len(m.Loudness))
			if a >= b {
				return 0
			}
			sum := 0.0
			for _, v := range m.Loudness[a:b] {
				sum += v
			}
			return 1 + sum/float64(b-a)
		})
	}
	add(all[0], ExcerptStart)
	for _, p := range choruses {
		add(p, ExcerptChorus)
	}
	return out
}
