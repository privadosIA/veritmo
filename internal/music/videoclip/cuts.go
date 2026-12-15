package videoclip

// Cutting a song into pieces from what is heard in it. The estimate of Build cuts a section evenly and splits its lines
// evenly among the shots; here the pieces start where a line is sung (or at a pause inside a line too long for a piece, or
// on a bar where nothing is sung, or at a change of loudness), on the nearest beat when that moves no word, each between
// the user's minimum and maximum (DefaultMinPieceSeconds and DefaultMaxPieceSeconds when none are given). A piece longer
// than the clip of the video model that animates it is cut again for the model only (SplitForModel); the pieces keep their
// cut. The types are this package's own because songmap imports videoclip: the caller translates its song map into a Timing.

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Limits of the cutting by the song map.
const (
	// DefaultMinPieceSeconds and DefaultMaxPieceSeconds are the limits of a piece when the user gives none.
	DefaultMinPieceSeconds = 4.0
	DefaultMaxPieceSeconds = 8.0
	// MinPartSeconds is the shortest part a piece is cut into for a model whose clip is shorter than the piece.
	MinPartSeconds = 1.5
	// snapSeconds is how far a cut may move to land on a beat.
	snapSeconds = 0.15
	// beatsPerBar is how many beats make the bars an instrumental stretch is cut on.
	beatsPerBar = 4
	// gridSeconds is the grid of the last resort: when a stretch has no place to cut that keeps the limits (a word held
	// longer than a clip), the cut may fall inside a word.
	gridSeconds = 0.25
	// instrumentalSeconds is how long nothing must be sung for a stretch to count as instrumental (and be cut on bars).
	instrumentalSeconds = 1.5
	// fallbackBeat is the spacing of the pulse assumed when the song map has no beats.
	fallbackBeat = 0.5
)

// ClipSecondsOf is the longest clip the animation engine makes, from the frames it makes at its rate: Wan 2.2 5B makes 121 frames
// at 24 fps (about 5 s) and AnimateDiff up to 32 at 8 fps. An engine not listed (or none) gets the clip of Wan, and the caller can
// give the figure it knows.
func ClipSecondsOf(engine string) float64 {
	switch engine {
	case "animatediff":
		return 4
	}
	return 5
}

// Word is a sung word with its time. Line is the number of the line it belongs to: the words of a line follow each
// other and share it.
type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Line  int     `json:"line"`
	// Doubt is DoubtMissing, DoubtDoubtful or DoubtSqueezed when the line of this word was not sung as written (its time is a guess), and
	// empty otherwise.
	Doubt string `json:"doubt,omitempty"`
	// Edited says the person put the text of this word right by hand (a chop's lines endpoint): its time is an even share of its line's, not a heard time.
	Edited bool `json:"edited,omitempty"`
}

// How a line was not sung as written (Word.Doubt, NotHeard.Heard).
const (
	DoubtMissing  = "missing"  // none of its words was heard
	DoubtDoubtful = "doubtful" // only a few of its words were heard
	DoubtSqueezed = "squeezed" // placed in less time than it can be sung in
)

// Span is a named stretch of the song (a section).
type Span struct {
	Tag   string
	Start float64
	End   float64
}

// Timing is what the cutting needs of a song map: when each word is sung, the beats and the sections.
type Timing struct {
	Words    []Word
	Beats    []float64
	Sections []Span
	// Checked says the words were compared with what was heard (Word.Doubt is then meaningful: empty is a line sung as written).
	Checked bool
	// Onsets are the times where the voice of the song starts after a silence (the separated voice), used to cut where the words cannot be
	// trusted and to measure how many cuts fall at the start of a voice. None when the voice was not separated.
	Onsets []float64
	// doubt are the stretches whose words were not sung as written (set by BuildFromMap).
	doubt []Span
}

// NotHeard is a written line that was not sung as written; Heard is DoubtMissing, DoubtDoubtful or DoubtSqueezed.
type NotHeard struct {
	Line  int     `json:"line"`
	Text  string  `json:"text"`
	Heard string  `json:"heard"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// The ways to cut a song into pieces (Options.Way).
const (
	WayAuto    = "auto"    // between a minimum and a maximum length, at lines, pauses, bars and beats
	WayLine    = "line"    // one piece per sung line
	WaySection = "section" // one piece per section of the song
	WayFixed   = "fixed"   // every N seconds, on the nearest beat
)

// minSliceSeconds is the shortest piece the line, section and fixed ways make: a cut closer than this to the one before is dropped.
const minSliceSeconds = 0.5

// How a cut was found, from the most to the least wanted (Shot.Cut).
const (
	CutStart = "start"    // the first shot
	CutLine  = "line"     // where a line (or a section) starts
	CutPause = "pause"    // at a pause inside a line too long for one clip
	CutLoud  = "loudness" // at a clear change of loudness
	CutBar   = "bar"      // on a bar line where nothing is sung
	CutBeat  = "beat"     // on a beat: nothing better in reach
	CutGrid  = "grid"     // on the grid, possibly inside a held word: nothing else keeps the limits
	CutOnset = "onset"    // where the voice starts after a silence, inside a stretch whose words were not sung as written
)

// CutReport says how the song was cut.
type CutReport struct {
	// Shots is how many shots there are and Snapped how many of their cuts moved onto a beat.
	Shots   int
	Snapped int
	// Kinds counts the cuts by how they were found (the first shot has none).
	Kinds map[string]int
	// InWord is how many cuts fall inside a word: only when a word is held longer than the longest piece.
	InWord int
	// Min and Max are the limits the pieces were cut between. Relaxed says that no cut kept them (the song is too short for its
	// minimum, or its words leave no way) and Min was lowered to what the cuts needed.
	Min, Max float64
	Relaxed  bool
	// NoWords says the song map had no words: the cuts follow the beats and the loudness only.
	NoWords bool
	// NotHeard are the lines that were not sung as written (the words were compared with what was heard); the cuts there follow the voice's
	// onsets, then the bars and the beats, and Doubtful is how many shots touch them.
	NotHeard []NotHeard
	Doubtful int
	// OnsetCuts is how many cuts there are and OnsetNear how many of them fall within OnsetWindow seconds of a start of the voice: only when
	// the song has the onsets of its separated voice. It is the measure of how well the cuts sit on what is sung.
	OnsetCuts, OnsetNear int
	// OnsetChance is the share (0 to 1) of the song that lies within OnsetWindow seconds of a start of the voice: where a cut placed at random would
	// score. The voice of a sung song starts after a silence only a dozen times in a minute, so OnsetNear means little without it.
	OnsetChance float64
}

// OnsetWindow is how near, in seconds, a cut must be to a start of the voice to count as on it.
const OnsetWindow = 0.5

type kind struct {
	name    string
	penalty float64
}

var (
	kLine  = kind{CutLine, 0}
	kPause = kind{CutPause, 1}
	kOnset = kind{CutOnset, 1.5}
	kLoud  = kind{CutLoud, 0.5}
	kBar   = kind{CutBar, 2}
	kBeat  = kind{CutBeat, 3}
	kGrid  = kind{CutGrid, 20}
)

type candidate struct {
	t       float64
	k       kind
	extra   float64 // added to the penalty of the kind (a longer pause is better)
	snapped bool
}

// BuildFromMap cuts the song into pieces between o.MinPieceSeconds and o.MaxPieceSeconds (4 and 8 s when zero). o.Timing holds the
// words, the beats and the sections; a song with no words is cut on its beats and, with o.Envelope, at the changes of its loudness
// (CutReport.NoWords). ShotSeconds, when given, is the length the cuts aim at. The pieces last their place in the song plus the
// crossfade of o.TransitionSeconds into the next one (Shot.Duration); the clip of a model is not looked at here (see SplitForModel).
func BuildFromMap(o Options) ([]Shot, CutReport, error) {
	var rep CutReport
	if o.AudioSeconds <= 0 {
		return nil, rep, fmt.Errorf("videoclip: the song has no length")
	}
	minS, maxS := o.MinPieceSeconds, o.MaxPieceSeconds
	if minS <= 0 {
		minS = DefaultMinPieceSeconds
	}
	if maxS <= 0 {
		maxS = DefaultMaxPieceSeconds
	}
	if minS > maxS {
		return nil, rep, fmt.Errorf("videoclip: the shortest piece (%vs) is longer than the longest (%vs)", minS, maxS)
	}
	if o.TransitionSeconds < 0 {
		return nil, rep, fmt.Errorf("videoclip: the transition cannot be negative")
	}
	rep.Min, rep.Max = minS, maxS
	target := o.ShotSeconds
	if target <= 0 {
		target = (minS + maxS) / 2
	}
	target = math.Min(math.Max(target, minS), maxS)

	var tm Timing
	if o.Timing != nil {
		tm = *o.Timing
	}
	words := cleanWords(tm.Words, o.AudioSeconds)
	rep.NoWords = len(words) == 0
	// The words of a line that was not sung as written have false times: the cuts do not follow them (the voice's onsets, the bars and the
	// beats do), and the pieces over them are marked.
	cutWords, doubt := trusted(words)
	tm.doubt = doubt
	rep.NotHeard = notHeard(words)
	var cuts []candidate
	ok := true
	switch o.Way {
	case "", WayAuto:
		cuts, ok = cutsOf(cutWords, tm, o.Envelope, o.AudioSeconds, minS, maxS, target)
	case WayLine, WaySection, WayFixed:
		var err error
		if cuts, err = waysCuts(o.Way, cutWords, tm, o.AudioSeconds, o.EverySeconds); err != nil {
			return nil, rep, err
		}
		rep.Min, rep.Max = 0, 0 // the user chose the size of the pieces: there are no limits to report
	default:
		return nil, rep, fmt.Errorf("videoclip: the way to cut %q must be auto, line, section or fixed", o.Way)
	}
	if !ok {
		// No way keeps the minimum (a song shorter than twice of it, or one the words leave no room in): lower it and say so.
		rep.Relaxed = true
		for lo := minS / 2; ; lo /= 2 {
			if cuts, ok = cutsOf(cutWords, tm, o.Envelope, o.AudioSeconds, lo, maxS, math.Min(target, maxS)); ok {
				rep.Min = lo
				break
			}
			if lo < 0.2 {
				return nil, rep, fmt.Errorf("videoclip: the song cannot be cut into pieces of %v to %vs", minS, maxS)
			}
		}
	}

	bounds := make([]float64, 0, len(cuts)+2)
	bounds = append(bounds, 0)
	for _, c := range cuts {
		bounds = append(bounds, c.t)
	}
	bounds = append(bounds, o.AudioSeconds)
	rep.Kinds = map[string]int{}
	shots := make([]Shot, 0, len(bounds)-1)
	for i := 0; i+1 < len(bounds); i++ {
		sh := Shot{Start: bounds[i], Seconds: bounds[i+1] - bounds[i], Cut: CutStart}
		if i > 0 {
			c := cuts[i-1]
			sh.Cut, sh.Snapped = c.k.name, c.snapped
			rep.Kinds[c.k.name]++
			if c.snapped {
				rep.Snapped++
			}
			if insideWord(cutWords, c.t) {
				rep.InWord++
			}
			if len(tm.Onsets) > 0 {
				rep.OnsetChance = onsetChance(tm.Onsets, o.AudioSeconds)
				rep.OnsetCuts++
				if nearAny(tm.Onsets, c.t, OnsetWindow) {
					rep.OnsetNear++
				}
			}
		}
		sh.Section = sectionAt(tm.Sections, sh.Start)
		sh.Words = wordsIn(words, bounds[i], bounds[i+1], i+2 == len(bounds))
		sh.Lines = linesOf(sh.Words)
		for _, d := range doubt {
			if d.Start < bounds[i+1] && d.End > bounds[i] {
				sh.Doubtful = true
			}
		}
		if sh.Doubtful {
			rep.Doubtful++
		}
		shots = append(shots, sh)
	}
	rep.Shots = len(shots)
	finishShots(shots, o.TransitionSeconds)
	return shots, rep, nil
}

// cutsOf chooses where to cut a stretch of total seconds (words, beats and sections are in its own time, from 0): the cuts, or
// false when no way keeps the limits.
func cutsOf(words []Word, t Timing, env []float64, total, minS, maxS, target float64) ([]candidate, bool) {
	cands := candidates(words, t, env, total, maxS)
	cuts, ok := bestCuts(cands, total, minS, maxS, target)
	if !ok {
		// A held word longer than a piece: allow cutting on a grid, inside the word if need be.
		cands = append(cands, gridCandidates(total)...)
		cuts, ok = bestCuts(cands, total, minS, maxS, target)
	}
	return cuts, ok
}

// Part is the piece of a shot a model animates when its clip is shorter than the shot.
type Part struct {
	Start   float64
	Seconds float64
}

// SplitForModel gives each shot longer than the clip of the model (o.ClipSeconds, less the crossfade into the next shot) the parts the
// model makes it in, cut again at the shot's best inner points (the same candidates as BuildFromMap, parts of at least MinPartSeconds):
// the shots keep their cut, and the parts are only for the model. Shots that fit get no parts. It returns how many shots were split.
func SplitForModel(shots []Shot, o Options) (int, error) {
	if o.ClipSeconds <= 0 {
		return 0, nil
	}
	maxPart := o.ClipSeconds - o.TransitionSeconds
	if maxPart < MinPartSeconds {
		return 0, fmt.Errorf("videoclip: a clip of %vs less a transition of %vs leaves less than %vs", o.ClipSeconds, o.TransitionSeconds, MinPartSeconds)
	}
	var tm Timing
	if o.Timing != nil {
		tm = *o.Timing
	}
	all := cleanWords(tm.Words, o.AudioSeconds)
	split := 0
	for i := range shots {
		sh := &shots[i]
		sh.Parts = nil
		if sh.Seconds <= maxPart+1e-9 {
			continue
		}
		local := Timing{}
		for _, w := range wordsIn(all, sh.Start, sh.Start+sh.Seconds, i == len(shots)-1) {
			w.Start, w.End = w.Start-sh.Start, math.Min(w.End-sh.Start, sh.Seconds)
			local.Words = append(local.Words, w)
		}
		for _, b := range tm.Beats {
			if b >= sh.Start && b < sh.Start+sh.Seconds {
				local.Beats = append(local.Beats, b-sh.Start)
			}
		}
		cuts, ok := cutsOf(local.Words, local, nil, sh.Seconds, MinPartSeconds, maxPart, maxPart*0.8)
		if !ok {
			return split, fmt.Errorf("videoclip: the shot at %.2fs cannot be cut into parts of %v to %vs", sh.Start, MinPartSeconds, maxPart)
		}
		at := 0.0
		for _, c := range cuts {
			sh.Parts = append(sh.Parts, Part{Start: sh.Start + at, Seconds: c.t - at})
			at = c.t
		}
		sh.Parts = append(sh.Parts, Part{Start: sh.Start + at, Seconds: sh.Seconds - at})
		split++
	}
	return split, nil
}

// cleanWords orders the words, keeps those that start inside the song and trims each to end before the next begins, so a
// cut at the start of a word is never inside the one before it.
func cleanWords(in []Word, total float64) []Word {
	w := make([]Word, 0, len(in))
	for _, x := range in {
		if x.Start < 0 || x.Start >= total {
			continue
		}
		if x.End < x.Start {
			x.End = x.Start
		}
		w = append(w, x)
	}
	sort.SliceStable(w, func(i, j int) bool { return w[i].Start < w[j].Start })
	for i := range w {
		if i+1 < len(w) && w[i].End > w[i+1].Start {
			w[i].End = w[i+1].Start
		}
		if w[i].End > total {
			w[i].End = total
		}
	}
	return w
}

// candidates are the places where a cut is wanted, from the most to the least wanted, each moved onto a beat when that
// changes no word's shot.
func candidates(words []Word, t Timing, env []float64, total, maxShot float64) []candidate {
	beats := beatsOf(t.Beats, total)
	var out []candidate

	// The start of every line.
	lineStart := 0
	for i := range words {
		if i == 0 || words[i].Line != words[i-1].Line {
			lineStart = i
			out = append(out, snapped(candidate{t: words[i].Start, k: kLine}, beats, words))
		}
		// A line too long for a clip may be cut at a pause between its words.
		if i > 0 && words[i].Line == words[i-1].Line {
			end := lineEnd(words, i)
			if words[end].End-words[lineStart].Start > maxShot {
				gap := words[i].Start - words[i-1].End
				out = append(out, snapped(candidate{t: words[i].Start, k: kPause, extra: 0.5 - math.Min(gap, 0.5)}, beats, words))
			}
		}
	}
	// Where the words cannot be trusted: the voice starting after a silence.
	for _, d := range t.doubt {
		for _, on := range t.Onsets {
			if on > d.Start && on < d.End && on < total && !insideWord(words, on) {
				out = append(out, snapped(candidate{t: on, k: kOnset}, beats, words))
			}
		}
	}
	// A clear change of loudness (a chorus coming in, a break dropping).
	for _, at := range loudnessChanges(env, total) {
		if !insideWord(words, at) {
			out = append(out, snapped(candidate{t: at, k: kLoud}, beats, words))
		}
	}
	// The start of every section where nothing is sung.
	for _, s := range t.Sections {
		if s.Start > 0 && s.Start < total && !insideWord(words, s.Start) {
			out = append(out, snapped(candidate{t: s.Start, k: kLine}, beats, words))
		}
	}
	// Every beat that is not inside a word: on the bar where nothing is sung, anywhere else as the last resort.
	for i, b := range beats {
		if b <= 0 || b >= total || insideWord(words, b) {
			continue
		}
		if i%beatsPerBar == 0 && silent(words, b, total) {
			out = append(out, candidate{t: b, k: kBar})
		} else {
			out = append(out, candidate{t: b, k: kBeat})
		}
	}
	return out
}

// loudnessChanges are the times, in seconds, of the clear changes of loudness of the song: the points where the average loudness of the
// three seconds after differs from that of the three before by at least minChange of their mean, the strongest within a second and a half.
func loudnessChanges(env []float64, total float64) []float64 {
	if len(env) < 8 {
		return nil
	}
	prefix := make([]float64, len(env)+1)
	for i, v := range env {
		prefix[i+1] = prefix[i] + v
	}
	mean := func(a, b float64) float64 {
		i, j := clampIdx(int(a/EnvelopeHop), len(env)), clampIdx(int(b/EnvelopeHop), len(env))
		if j <= i {
			return 0
		}
		return (prefix[j] - prefix[i]) / float64(j-i)
	}
	change := make([]float64, len(env))
	for k := range env {
		t := float64(k) * EnvelopeHop
		before, after := mean(t-contrastSeconds, t), mean(t, t+contrastSeconds)
		if level := (before + after) / 2; level > 0 {
			change[k] = math.Abs(after-before) / level
		}
	}
	reach := int(1.5 / EnvelopeHop)
	var out []float64
	for k, c := range change {
		t := float64(k) * EnvelopeHop
		if c < minChange || t <= 0 || t >= total {
			continue
		}
		best := true
		for j := k - reach; j <= k+reach; j++ {
			if j >= 0 && j < len(change) && (change[j] > c || (change[j] == c && j < k)) {
				best = false
				break
			}
		}
		if best {
			out = append(out, t)
		}
	}
	return out
}

// lineEnd is the index of the last word of the line the word at i belongs to.
// waysCuts are the cuts of the line, section and fixed ways: where each line (one with words that can be trusted) or section starts, or every
// `every` seconds on the nearest beat. A cut closer than minSliceSeconds to the one before, or to the end of the song, is dropped.
func waysCuts(way string, words []Word, t Timing, total, every float64) ([]candidate, error) {
	var raw []candidate
	switch way {
	case WayLine:
		for i, w := range words {
			if i == 0 || w.Line != words[i-1].Line {
				raw = append(raw, candidate{t: w.Start, k: kLine})
			}
		}
	case WaySection:
		for _, s := range t.Sections {
			raw = append(raw, candidate{t: s.Start, k: kLine})
		}
	case WayFixed:
		if every < 1 || every > 600 || math.IsNaN(every) {
			return nil, fmt.Errorf("videoclip: the fixed way needs a piece length between 1 and 600 seconds")
		}
		beats := beatsOf(t.Beats, total)
		for at := every; at < total; at += every {
			c := candidate{t: at, k: kGrid}
			if i := nearestIndex(beats, at); i >= 0 && math.Abs(beats[i]-at) <= every/2 {
				c = candidate{t: beats[i], k: kBeat}
			}
			raw = append(raw, c)
		}
	}
	sort.SliceStable(raw, func(i, j int) bool { return raw[i].t < raw[j].t })
	var out []candidate
	last := 0.0
	for _, c := range raw {
		if c.t-last < minSliceSeconds || total-c.t < minSliceSeconds {
			continue
		}
		out = append(out, c)
		last = c.t
	}
	return out, nil
}

// nearestIndex is the index of the time of the sorted list nearest to t, or -1 when it is empty.
func nearestIndex(times []float64, t float64) int {
	if len(times) == 0 {
		return -1
	}
	i := sort.SearchFloat64s(times, t)
	if i == len(times) || (i > 0 && t-times[i-1] <= times[i]-t) {
		i--
	}
	return i
}

// trusted are the words whose times can be cut at, and the stretches the others take (a run of words of lines not sung as written, from the start of
// the first to the end of the last).
func trusted(words []Word) ([]Word, []Span) {
	out := make([]Word, 0, len(words))
	var spans []Span
	for i, w := range words {
		if w.Doubt == "" {
			out = append(out, w)
			continue
		}
		if i > 0 && words[i-1].Doubt != "" {
			spans[len(spans)-1].End = w.End
		} else {
			spans = append(spans, Span{Tag: "doubt", Start: w.Start, End: w.End})
		}
	}
	return out, spans
}

// notHeard lists the lines whose words carry a doubt, in order.
func notHeard(words []Word) []NotHeard {
	var out []NotHeard
	for i, w := range words {
		if w.Doubt == "" {
			continue
		}
		if i > 0 && words[i-1].Doubt != "" && words[i-1].Line == w.Line {
			l := &out[len(out)-1]
			l.Text += " " + w.Text
			l.End = w.End
			continue
		}
		out = append(out, NotHeard{Line: w.Line, Text: w.Text, Heard: w.Doubt, Start: w.Start, End: w.End})
	}
	return out
}

// nearAny says whether some time of the sorted list is within window of t.
// onsetChance is the share of a song of the given length that lies within OnsetWindow of one of the onsets: the chance a cut at a random time is
// near one.
func onsetChance(onsets []float64, seconds float64) float64 {
	if seconds <= 0 {
		return 0
	}
	covered, end := 0.0, 0.0
	for _, t := range onsets {
		from, to := math.Max(0, t-OnsetWindow), math.Min(seconds, t+OnsetWindow)
		if from < end {
			from = end
		}
		if to > from {
			covered += to - from
			end = to
		}
	}
	return math.Round(covered/seconds*1000) / 1000
}

func nearAny(times []float64, t, window float64) bool {
	i := sort.SearchFloat64s(times, t)
	return (i < len(times) && times[i]-t <= window) || (i > 0 && t-times[i-1] <= window)
}

func lineEnd(words []Word, i int) int {
	for i+1 < len(words) && words[i+1].Line == words[i].Line {
		i++
	}
	return i
}

// beatsOf is the beats inside the song, or a plain pulse when the map has none.
func beatsOf(beats []float64, total float64) []float64 {
	var out []float64
	for _, b := range beats {
		if b >= 0 && b < total {
			out = append(out, b)
		}
	}
	if len(out) >= 2 {
		sort.Float64s(out)
		return out
	}
	out = out[:0]
	for b := 0.0; b < total; b += fallbackBeat {
		out = append(out, b)
	}
	return out
}

// silent says whether t is inside an instrumental stretch: nothing is sung at t and nothing for instrumentalSeconds around it.
func silent(words []Word, t, total float64) bool {
	i := sort.Search(len(words), func(i int) bool { return words[i].Start > t })
	prevEnd, nextStart := 0.0, total
	if i > 0 {
		prevEnd = words[i-1].End
	}
	if i < len(words) {
		nextStart = words[i].Start
	}
	return prevEnd <= t && nextStart-prevEnd >= instrumentalSeconds
}

// insideWord says whether t falls strictly inside a word, where a cut would split it.
func insideWord(words []Word, t float64) bool {
	i := sort.Search(len(words), func(i int) bool { return words[i].Start >= t })
	return i > 0 && words[i-1].Start < t && t < words[i-1].End
}

// snapped moves a candidate to the nearest beat within snapSeconds when that neither lands inside a word nor takes a
// word's start across the cut (a line must not lose its first word to the shot before).
func snapped(c candidate, beats []float64, words []Word) candidate {
	best, bestD := 0.0, math.Inf(1)
	for _, b := range beats {
		d := math.Abs(b - c.t)
		if d < bestD {
			best, bestD = b, d
		}
		if b > c.t+snapSeconds {
			break
		}
	}
	if bestD == 0 || bestD > snapSeconds || insideWord(words, best) {
		return c
	}
	lo, hi := math.Min(best, c.t), math.Max(best, c.t)
	for _, w := range words {
		// A word that starts between the old and the new cut would change shot (the one starting at c.t stays put when
		// the cut moves back, but not when it moves on).
		if w.Start >= lo && w.Start <= hi && w.Start != c.t {
			return c
		}
		if best > c.t && w.Start == c.t {
			return c
		}
	}
	c.t, c.snapped = best, true
	return c
}

func gridCandidates(total float64) []candidate {
	var out []candidate
	for t := gridSeconds; t < total; t += gridSeconds {
		out = append(out, candidate{t: t, k: kGrid})
	}
	return out
}

// bestCuts chooses the cuts: the path from 0 to the end through the candidates whose shots are all between minShot and
// maxShot, with the least penalty (cuts of a less wanted kind, shots far from the target length). ok is false when no
// path exists.
func bestCuts(in []candidate, total, minShot, maxShot, target float64) (cuts []candidate, ok bool) {
	if total <= maxShot+1e-9 { // a song no longer than a shot is one shot
		return nil, true
	}
	c := make([]candidate, 0, len(in)+2)
	c = append(c, candidate{t: 0})
	for _, x := range in {
		if x.t > 0 && x.t < total {
			c = append(c, x)
		}
	}
	sort.SliceStable(c[1:], func(i, j int) bool {
		a, b := c[1+i], c[1+j]
		if a.t != b.t {
			return a.t < b.t
		}
		return a.k.penalty+a.extra < b.k.penalty+b.extra
	})
	// Drop the cuts that fall on the same instant: the first one (the most wanted) stays.
	d := c[:1]
	for _, x := range c[1:] {
		if x.t-d[len(d)-1].t > 1e-3 {
			d = append(d, x)
		}
	}
	c = append(d, candidate{t: total})
	n := len(c)
	cost := make([]float64, n)
	from := make([]int, n)
	for i := 1; i < n; i++ {
		cost[i], from[i] = math.Inf(1), -1
		for j := i - 1; j >= 0; j-- {
			l := c[i].t - c[j].t
			if l > maxShot+1e-9 {
				break
			}
			if l < minShot-1e-9 || math.IsInf(cost[j], 1) {
				continue
			}
			dev := (l - target) / target
			sum := cost[j] + c[i].k.penalty + c[i].extra + 2*dev*dev
			if sum < cost[i] {
				cost[i], from[i] = sum, j
			}
		}
	}
	if math.IsInf(cost[n-1], 1) {
		return nil, false
	}
	for i := from[n-1]; i > 0; i = from[i] {
		cuts = append(cuts, c[i])
	}
	for l, r := 0, len(cuts)-1; l < r; l, r = l+1, r-1 {
		cuts[l], cuts[r] = cuts[r], cuts[l]
	}
	return cuts, true
}

// sectionAt is the tag of the section that holds t.
func sectionAt(sections []Span, t float64) string {
	tag := ""
	for _, s := range sections {
		if s.Start <= t+1e-9 && (t < s.End || tag == "") {
			tag = s.Tag
		}
	}
	return tag
}

// wordsIn are the words that start in [from, to) (up to the end of the song for the last shot).
func wordsIn(words []Word, from, to float64, last bool) []Word {
	var out []Word
	for _, w := range words {
		if w.Start >= from-1e-9 && (w.Start < to-1e-9 || last) {
			out = append(out, w)
		}
	}
	return out
}

// linesOf are the lines sung in a stretch, one per line number, from the words in it.
func linesOf(words []Word) []string {
	var out []string
	var cur []string
	for i, w := range words {
		if i > 0 && w.Line != words[i-1].Line {
			out = append(out, strings.Join(cur, " "))
			cur = nil
		}
		cur = append(cur, w.Text)
	}
	if len(cur) > 0 {
		out = append(out, strings.Join(cur, " "))
	}
	return out
}
