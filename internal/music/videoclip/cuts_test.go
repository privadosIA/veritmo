package videoclip

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// lineSpec is one sung line of a synthetic song: where it starts, how many words, how long each lasts and the pause
// between two words.
type lineSpec struct {
	start float64
	words int
	word  float64
	gap   float64
	held  float64 // the last word is held this long (0: as the others)
}

// songOf builds the timing of a synthetic song: a beat grid at bpm and the lines given, each numbered in order.
func songOf(total, bpm, firstBeat float64, lines []lineSpec, sections []Span) *Timing {
	t := &Timing{Sections: sections}
	for b := firstBeat; b < total; b += 60 / bpm {
		t.Beats = append(t.Beats, b)
	}
	for n, l := range lines {
		at := l.start
		for i := 0; i < l.words; i++ {
			d := l.word
			if i == l.words-1 && l.held > 0 {
				d = l.held
			}
			t.Words = append(t.Words, Word{Text: fmt.Sprintf("p%d_%d", n, i), Start: at, End: at + d, Line: n})
			at += d + l.gap
		}
	}
	return t
}

// The three songs the cuts are checked on, shaped after the owner's: a fast one, one with a long instrumental intro and one
// with long held lines. They are synthetic: the real maps live in the database of a running server.
func fastSong() (*Timing, float64) {
	var lines []lineSpec
	for i := 0; i < 30; i++ { // 1.6 s lines, almost no pause between them, 150 bpm
		lines = append(lines, lineSpec{start: 1.2 + float64(i)*1.68, words: 5, word: 0.28, gap: 0.04})
	}
	return songOf(54, 150, 0.2, lines, []Span{{"Verse", 0, 27}, {"Chorus", 27, 54}}), 54
}

func longIntroSong() (*Timing, float64) {
	var lines []lineSpec
	for i := 0; i < 8; i++ { // 24 s of intro, then 3 s lines with a breath, then a 10 s break and four more
		lines = append(lines, lineSpec{start: 24 + float64(i)*3.4, words: 6, word: 0.4, gap: 0.12})
	}
	for i := 0; i < 4; i++ {
		lines = append(lines, lineSpec{start: 64 + float64(i)*3.4, words: 6, word: 0.4, gap: 0.12})
	}
	return songOf(82, 100, 0.5, lines, []Span{{"Intro", 0, 24}, {"Verse", 24, 51.2}, {"Break", 51.2, 64}, {"Chorus", 64, 82}}), 82
}

func heldSong() (*Timing, float64) {
	var lines []lineSpec
	for i := 0; i < 5; i++ { // 10 s lines of ten words, the last held 2 s, a long breath between lines
		lines = append(lines, lineSpec{start: 2 + float64(i)*12.5, words: 10, word: 0.6, gap: 0.2, held: 2})
	}
	return songOf(66, 70, 0.3, lines, []Span{{"Verse", 0, 66}}), 66
}

func insideAnyWord(words []Word, t float64) bool {
	for _, w := range words {
		if w.Start+1e-6 < t && t < w.End-1e-6 {
			return true
		}
	}
	return false
}

// checkShots verifies what the spec asks of any cut: the shots follow each other and cover the song, none is too long (or,
// except the last, too short), no cut splits a word, and every word is in one shot.
func checkShots(t *testing.T, name string, shots []Shot, rep CutReport, tm *Timing, total, trans float64) {
	t.Helper()
	if len(shots) == 0 {
		t.Fatalf("%s: no shots", name)
	}
	at := 0.0
	var sung int
	for i, s := range shots {
		if math.Abs(s.Start-at) > 1e-6 {
			t.Errorf("%s: shot %d starts at %.3f, the one before ended at %.3f", name, i+1, s.Start, at)
		}
		at = s.Start + s.Seconds
		if s.Seconds > rep.Max+1e-6 {
			t.Errorf("%s: shot %d lasts %.2fs, over %.2fs", name, i+1, s.Seconds, rep.Max)
		}
		if s.Seconds < rep.Min-1e-6 && len(shots) > 1 {
			t.Errorf("%s: shot %d lasts %.2fs, under %.2fs", name, i+1, s.Seconds, rep.Min)
		}
		if i > 0 && insideAnyWord(tm.Words, s.Start) {
			t.Errorf("%s: shot %d starts at %.3f, inside a word", name, i+1, s.Start)
		}
		for _, w := range s.Words {
			if w.Start < s.Start-1e-6 || w.Start >= s.Start+s.Seconds+1e-6 {
				t.Errorf("%s: shot %d holds the word %s sung at %.2f, outside %.2f-%.2f", name, i+1, w.Text, w.Start, s.Start, s.Start+s.Seconds)
			}
		}
		sung += len(s.Words)
		wantDur := s.Seconds
		if i < len(shots)-1 {
			wantDur += trans
		}
		if math.Abs(s.Duration-wantDur) > 1e-6 {
			t.Errorf("%s: shot %d lasts %.2f as a scene, want %.2f", name, i+1, s.Duration, wantDur)
		}
	}
	if math.Abs(at-total) > 1e-6 {
		t.Errorf("%s: the shots end at %.3f, the song at %.3f", name, at, total)
	}
	if sung != len(tm.Words) {
		t.Errorf("%s: %d words in the shots, %d in the song", name, sung, len(tm.Words))
	}
	if rep.InWord != 0 {
		t.Errorf("%s: %d cuts inside a word", name, rep.InWord)
	}
}

func TestBuildFromMapThreeSongs(t *testing.T) {
	for _, lim := range [][2]float64{{0, 0}, {2, 4.2}} { // the defaults (4 to 8 s) and short pieces
		t.Run(fmt.Sprintf("%v-%v", lim[0], lim[1]), func(t *testing.T) { threeSongs(t, lim[0], lim[1]) })
	}
}

func threeSongs(t *testing.T, minS, maxS float64) {
	const trans = 0.8
	cases := []struct {
		name string
		song func() (*Timing, float64)
		// splitLines is how many lines may be split between two shots (the held song has lines longer than a clip).
		splitLines int
	}{
		{"fast", fastSong, 0},
		{"long intro", longIntroSong, 0},
		{"held lines", heldSong, 99},
	}
	for _, c := range cases {
		tm, total := c.song()
		shots, rep, err := BuildFromMap(Options{AudioSeconds: total, TransitionSeconds: trans, Timing: tm, MinPieceSeconds: minS, MaxPieceSeconds: maxS})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		checkShots(t, c.name, shots, rep, tm, total, trans)

		// A line that fits in one shot is not split between two.
		seen := map[int]int{}
		for _, s := range shots {
			lines := map[int]bool{}
			for _, w := range s.Words {
				lines[w.Line] = true
			}
			for l := range lines {
				seen[l]++
			}
		}
		split := 0
		for _, n := range seen {
			if n > 1 {
				split++
			}
		}
		if split > c.splitLines {
			t.Errorf("%s: %d lines split between shots, want at most %d", c.name, split, c.splitLines)
		}
		t.Logf("%s: %d shots, %d snapped, cuts %v", c.name, rep.Shots, rep.Snapped, rep.Kinds)
	}
}

func TestBuildFromMapCutsAtLineStarts(t *testing.T) {
	// Three-second lines with a breath: every shot is a line or two, each starting at a line.
	var lines []lineSpec
	for i := 0; i < 6; i++ {
		lines = append(lines, lineSpec{start: float64(i) * 3.2, words: 4, word: 0.6, gap: 0.1})
	}
	tm := songOf(19.2, 120, 0, lines, nil)
	shots, rep, err := BuildFromMap(Options{AudioSeconds: 19.2, TransitionSeconds: 0.8, Timing: tm, MinPieceSeconds: 2, MaxPieceSeconds: 4.2})
	if err != nil {
		t.Fatal(err)
	}
	checkShots(t, "lines", shots, rep, tm, 19.2, 0.8)
	for i, s := range shots {
		if i == 0 {
			continue
		}
		if s.Cut != CutLine {
			t.Errorf("shot %d starts by %q, want a line", i+1, s.Cut)
		}
		if len(s.Words) == 0 || s.Words[0].Start-s.Start > snapSeconds+1e-6 {
			t.Errorf("shot %d starts at %.2f and its first word at %v", i+1, s.Start, s.Words)
		}
	}
}

func TestBuildFromMapLinesTextFromWords(t *testing.T) {
	tm := &Timing{
		Words: []Word{
			{"uno", 0, 0.5, 0, "", false}, {"dos", 0.6, 1.1, 0, "", false},
			{"tres", 3, 3.5, 1, "", false}, {"cuatro", 3.6, 4.1, 1, "", false},
		},
		Beats: []float64{0, 1, 2, 3, 4, 5},
	}
	shots, _, err := BuildFromMap(Options{AudioSeconds: 6, Timing: tm, MinPieceSeconds: 2, MaxPieceSeconds: 4, ShotSeconds: 3})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range shots {
		got = append(got, strings.Join(s.Lines, "|"))
	}
	if strings.Join(got, ";") != "uno dos;tres cuatro" {
		t.Fatalf("lines per shot: %q", got)
	}
}

func TestBuildFromMapSnapsToBeatWithoutMovingWords(t *testing.T) {
	// A line starts 80 ms after a beat: the cut moves back onto the beat (into the breath), the word stays in the new shot.
	tm := &Timing{
		Words: []Word{{"a", 0.5, 1.5, 0, "", false}, {"b", 3.08, 4.5, 1, "", false}, {"c", 6.2, 7.5, 2, "", false}},
		Beats: []float64{0, 1, 2, 3, 4, 5, 6, 7, 8},
	}
	shots, rep, err := BuildFromMap(Options{AudioSeconds: 9, Timing: tm, MinPieceSeconds: 2, MaxPieceSeconds: 4, ShotSeconds: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(shots) < 2 || shots[1].Start != 3 || !shots[1].Snapped || rep.Snapped == 0 {
		t.Fatalf("shots %+v report %+v", shots, rep)
	}
	if len(shots[1].Words) == 0 || shots[1].Words[0].Text != "b" {
		t.Fatalf("the word sung at 3.08 must open the second shot: %+v", shots[1].Words)
	}

	// A beat just after the word's start would put the word in the shot before: the cut stays on the word.
	tm = &Timing{
		Words: []Word{{"a", 0.5, 1.5, 0, "", false}, {"b", 2.95, 3.04, 1, "", false}, {"c", 3.4, 4.5, 1, "", false}, {"d", 6.2, 7.5, 2, "", false}},
		Beats: []float64{0, 1, 2, 3, 4, 5, 6, 7, 8},
	}
	shots, _, err = BuildFromMap(Options{AudioSeconds: 9, Timing: tm, MinPieceSeconds: 2, MaxPieceSeconds: 4, ShotSeconds: 3})
	if err != nil {
		t.Fatal(err)
	}
	if shots[1].Start != 2.95 || shots[1].Snapped {
		t.Fatalf("the cut moved: %+v", shots[1])
	}
}

func TestBuildFromMapLongLineIsCutAtItsLongestPause(t *testing.T) {
	// One 9 s line with a breath of a second after its fifth word: the cut goes there.
	tm := &Timing{Beats: []float64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}}
	at := 0.0
	for i := 0; i < 12; i++ {
		tm.Words = append(tm.Words, Word{Text: fmt.Sprintf("w%d", i), Start: at, End: at + 0.5, Line: 0})
		at += 0.6
		if i == 4 {
			at += 1
		}
	}
	shots, rep, err := BuildFromMap(Options{AudioSeconds: 10, Timing: tm, MinPieceSeconds: 2, MaxPieceSeconds: 6, ShotSeconds: 4})
	if err != nil {
		t.Fatal(err)
	}
	checkShots(t, "long line", shots, rep, tm, 10, 0)
	if len(shots) != 2 || shots[1].Cut != CutPause || shots[1].Words[0].Text != "w5" {
		t.Fatalf("shots: %+v", shots)
	}
}

func TestBuildFromMapInstrumentalStretchIsCutOnBars(t *testing.T) {
	// 16 s of nothing at 120 bpm (a bar is 2 s) before the first line.
	tm := songOf(24, 120, 0, []lineSpec{{start: 16, words: 4, word: 0.8, gap: 0.2}, {start: 20, words: 4, word: 0.8, gap: 0.2}}, nil)
	shots, rep, err := BuildFromMap(Options{AudioSeconds: 24, TransitionSeconds: 0.8, Timing: tm, MinPieceSeconds: 2, MaxPieceSeconds: 4.2})
	if err != nil {
		t.Fatal(err)
	}
	checkShots(t, "intro", shots, rep, tm, 24, 0.8)
	if rep.Kinds[CutBar] == 0 {
		t.Fatalf("the intro was not cut on bars: %v", rep.Kinds)
	}
	for _, s := range shots {
		if s.Start < 16 && s.Cut == CutBar && math.Mod(s.Start, 2) > 1e-6 {
			t.Errorf("cut at %.3f is not on a bar", s.Start)
		}
	}
}

func TestBuildFromMapHeldWordLongerThanAClipIsCutInside(t *testing.T) {
	// A word held 8 s cannot be kept whole by 4.2 s shots: the limit wins and the report says so.
	tm := &Timing{Words: []Word{{"ah", 1, 9, 0, "", false}}, Beats: []float64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}}
	shots, rep, err := BuildFromMap(Options{AudioSeconds: 12, TransitionSeconds: 0.8, Timing: tm, MinPieceSeconds: 2, MaxPieceSeconds: 4.2})
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range shots {
		if s.Seconds > rep.Max+1e-6 {
			t.Errorf("shot %d lasts %.2f", i+1, s.Seconds)
		}
	}
	if rep.InWord == 0 {
		t.Fatalf("a cut had to fall inside the word: %+v", rep)
	}
}

func TestBuildFromMapShortSongIsOneShot(t *testing.T) {
	tm := &Timing{Words: []Word{{"hola", 0.2, 0.9, 0, "", false}}, Beats: []float64{0, 0.5, 1, 1.5}}
	shots, _, err := BuildFromMap(Options{AudioSeconds: 3, Timing: tm})
	if err != nil || len(shots) != 1 || shots[0].Seconds != 3 {
		t.Fatalf("%+v %v", shots, err)
	}
}

func TestBuildFromMapRefuses(t *testing.T) {
	good := &Timing{Words: []Word{{"a", 1, 2, 0, "", false}}}
	for name, o := range map[string]Options{
		"no length":         {Timing: good},
		"min over max":      {AudioSeconds: 10, Timing: good, MinPieceSeconds: 6, MaxPieceSeconds: 5},
		"negative fade":     {AudioSeconds: 10, Timing: good, TransitionSeconds: -1},
		"min over max (de)": {AudioSeconds: 10, Timing: good, MinPieceSeconds: 9},
	} {
		if _, _, err := BuildFromMap(o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The user's limits are the pieces' limits: 3 to 5 s, and 4 to 8 s when none are given.
func TestBuildFromMapUsesTheUsersLimits(t *testing.T) {
	tm, total := fastSong()
	for _, c := range []struct{ min, max, wantMin, wantMax float64 }{{0, 0, 4, 8}, {3, 5, 3, 5}, {6, 0, 6, 8}} {
		shots, rep, err := BuildFromMap(Options{AudioSeconds: total, Timing: tm, MinPieceSeconds: c.min, MaxPieceSeconds: c.max})
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if rep.Min != c.wantMin || rep.Max != c.wantMax || rep.Relaxed {
			t.Errorf("%+v: report %+v", c, rep)
		}
		for i, s := range shots {
			if s.Seconds > c.wantMax+1e-6 || (s.Seconds < c.wantMin-1e-6 && i < len(shots)-1) {
				t.Errorf("%+v: piece %d lasts %.2f", c, i+1, s.Seconds)
			}
		}
	}
}

// A song shorter than its minimum is one piece; one that cannot be cut between the limits lowers the minimum and says so.
func TestBuildFromMapRelaxesTheMinimumWhenNothingFits(t *testing.T) {
	tm := &Timing{Words: []Word{{"hola", 0.2, 0.9, 0, "", false}}}
	shots, rep, err := BuildFromMap(Options{AudioSeconds: 3, Timing: tm})
	if err != nil || len(shots) != 1 || rep.Relaxed {
		t.Fatalf("a short song is one piece: %+v %+v %v", shots, rep, err)
	}
	// 9 s between 5 and 8: one piece is too long, two are too short.
	shots, rep, err = BuildFromMap(Options{AudioSeconds: 9, Timing: &Timing{Words: []Word{{"a", 0.5, 1, 0, "", false}}}, MinPieceSeconds: 5, MaxPieceSeconds: 8})
	if err != nil || !rep.Relaxed || rep.Min >= 5 || len(shots) != 2 {
		t.Fatalf("%+v %+v %v", shots, rep, err)
	}
	for _, s := range shots {
		if s.Seconds > 8+1e-6 {
			t.Errorf("a piece lasts %.2f", s.Seconds)
		}
	}
}

// A song with no words is cut on its beats (bars) and at the changes of its loudness, and the report says there were no words.
func TestBuildFromMapWithoutWordsFollowsTheBeatsAndTheLoudness(t *testing.T) {
	tm := &Timing{}
	for b := 0.0; b < 60; b += 0.5 { // 120 bpm
		tm.Beats = append(tm.Beats, b)
	}
	// quiet for 26 s, then loud: the change at 26 s is where a cut is wanted (not on a bar line: bars are every 2 s... 26 is one; use 27)
	env := make([]float64, 240)
	for i := range env {
		env[i] = 0.1
		if float64(i)*EnvelopeHop >= 27 {
			env[i] = 0.5
		}
	}
	shots, rep, err := BuildFromMap(Options{AudioSeconds: 60, Timing: tm, Envelope: env})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.NoWords || rep.Kinds[CutLoud] == 0 {
		t.Fatalf("report %+v", rep)
	}
	at := false
	for _, s := range shots {
		if s.Cut == CutLoud && math.Abs(s.Start-27) < 0.6 {
			at = true
		}
		if len(s.Words) != 0 {
			t.Errorf("a piece with words in a song with none")
		}
	}
	if !at {
		t.Errorf("no cut at the change of loudness near 27 s: %+v", shots)
	}
	// with nothing at all (no beats, no loudness) it is cut evenly on a plain pulse, still between the limits
	shots, rep, err = BuildFromMap(Options{AudioSeconds: 30})
	if err != nil || !rep.NoWords {
		t.Fatal(err)
	}
	for i, s := range shots {
		if s.Seconds > 8+1e-6 || (s.Seconds < 4-1e-6 && i < len(shots)-1) {
			t.Errorf("piece %d lasts %.2f", i+1, s.Seconds)
		}
	}
}

// A piece longer than the clip of the model is cut again for the model only: its cut and the others are untouched.
func TestSplitForModel(t *testing.T) {
	tm, total := fastSong()
	o := Options{AudioSeconds: total, TransitionSeconds: 0.8, Timing: tm}
	shots, _, err := BuildFromMap(o)
	if err != nil {
		t.Fatal(err)
	}
	before := fmt.Sprint(shots)
	o.ClipSeconds = 5 // a part lasts at most 4.2 s
	n, err := SplitForModel(shots, o)
	if err != nil || n == 0 {
		t.Fatalf("split %d shots: %v", n, err)
	}
	split := 0
	for i, s := range shots {
		if len(s.Parts) == 0 {
			if s.Seconds > 4.2+1e-6 {
				t.Errorf("piece %d lasts %.2f and has no parts", i+1, s.Seconds)
			}
			continue
		}
		split++
		at := s.Start
		for _, p := range s.Parts {
			if math.Abs(p.Start-at) > 1e-6 || p.Seconds > 4.2+1e-6 || p.Seconds < MinPartSeconds-1e-6 {
				t.Errorf("piece %d part %+v after %.3f", i+1, p, at)
			}
			if i > 0 || p.Start > s.Start {
				if insideAnyWord(tm.Words, p.Start) {
					t.Errorf("piece %d: a part starts inside a word at %.3f", i+1, p.Start)
				}
			}
			at = p.Start + p.Seconds
		}
		if math.Abs(at-(s.Start+s.Seconds)) > 1e-6 {
			t.Errorf("piece %d: its parts end at %.3f, it ends at %.3f", i+1, at, s.Start+s.Seconds)
		}
	}
	if split != n {
		t.Errorf("%d pieces have parts, %d reported", split, n)
	}
	// the pieces themselves did not move
	for i := range shots {
		shots[i].Parts = nil
	}
	if fmt.Sprint(shots) != before {
		t.Error("splitting for the model changed the pieces")
	}
	// a clip too short for a fade, and no clip at all
	if _, err := SplitForModel(shots, Options{AudioSeconds: total, Timing: tm, ClipSeconds: 1, TransitionSeconds: 0.8}); err == nil {
		t.Error("a clip of 1 s with a fade of 0.8 s was accepted")
	}
	if n, err := SplitForModel(shots, Options{AudioSeconds: total, Timing: tm}); n != 0 || err != nil {
		t.Errorf("no clip length: %d %v", n, err)
	}
}

func TestBuildFromMapIsDeterministic(t *testing.T) {
	tm, total := fastSong()
	o := Options{AudioSeconds: total, TransitionSeconds: 0.8, Timing: tm}
	a, _, _ := BuildFromMap(o)
	b, _, _ := BuildFromMap(o)
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatal("two cuts of the same song differ")
	}
}

// A song of 60 s with a line of four words every 5 s from 2 s on; the lines 3 and 4 (17 s and 22 s) were not sung as written, so their times are
// guesses: the cuts there must not follow them.
func doubtfulSong() *Timing {
	t := &Timing{Checked: true}
	for b := 0.0; b < 60; b += 0.5 {
		t.Beats = append(t.Beats, b)
	}
	for l := 0; l < 11; l++ {
		at := 2 + float64(l)*5
		for i := 0; i < 4; i++ {
			w := Word{Text: fmt.Sprintf("l%dw%d", l, i), Start: at + float64(i)*0.5, End: at + float64(i)*0.5 + 0.4, Line: l}
			if l == 3 || l == 4 {
				w.Doubt = DoubtMissing
			}
			t.Words = append(t.Words, w)
		}
	}
	// the voice starts after a silence at the start of every real line and, inside the doubtful stretch, at 19.3 and 23.6 s
	for _, on := range []float64{2, 7, 12, 19.3, 23.6, 27, 32, 37, 42, 47, 52} {
		t.Onsets = append(t.Onsets, on)
	}
	return t
}

func TestBuildFromMapDoesNotCutAtLinesNotSungAsWritten(t *testing.T) {
	shots, rep, err := BuildFromMap(Options{AudioSeconds: 60, Timing: doubtfulSong()})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.NotHeard) != 2 || rep.NotHeard[0].Line != 3 || rep.NotHeard[1].Line != 4 || rep.NotHeard[0].Heard != DoubtMissing || rep.NotHeard[0].Text != "l3w0 l3w1 l3w2 l3w3" {
		t.Fatalf("lines not heard: %+v", rep.NotHeard)
	}
	doubtful := 0
	for i, sh := range shots {
		if i == 0 {
			continue
		}
		// no cut is at the start of a doubtful line (17 s and 22 s): the line start is not a candidate there
		if sh.Cut == CutLine && ((sh.Start > 16.9 && sh.Start < 17.1) || (sh.Start > 21.9 && sh.Start < 22.1)) {
			t.Errorf("shot %d is cut at %.2f as a line start of a line that was not sung as written", i, sh.Start)
		}
		if sh.Doubtful {
			doubtful++
			if sh.Start+sh.Seconds <= 17 || sh.Start >= 24 {
				t.Errorf("shot %d (%.2f-%.2f) is marked doubtful and does not touch the lines", i, sh.Start, sh.Start+sh.Seconds)
			}
		} else if sh.Start < 24 && sh.Start+sh.Seconds > 17 {
			t.Errorf("shot %d (%.2f-%.2f) touches the doubtful lines and is not marked", i, sh.Start, sh.Start+sh.Seconds)
		}
		// the words of the doubtful lines stay in the shot (they are guesses, not lost)
	}
	if rep.Doubtful != doubtful || doubtful == 0 {
		t.Errorf("%d doubtful shots, the report says %d", doubtful, rep.Doubtful)
	}
	total := 0
	for _, sh := range shots {
		total += len(sh.Words)
	}
	if total != 44 {
		t.Errorf("%d words in the shots, 44 in the song", total)
	}
	// how many cuts are at a start of the voice is measured
	if rep.OnsetCuts != len(shots)-1 || rep.OnsetNear == 0 || rep.OnsetNear > rep.OnsetCuts {
		t.Errorf("onsets near %d of %d cuts", rep.OnsetNear, rep.OnsetCuts)
	}
}

func TestBuildFromMapUsesTheVoiceOnsetInsideTheDoubtfulStretch(t *testing.T) {
	tm := doubtfulSong()
	// only onsets can be cut at in the stretch: give it the one at 19.3 and take the beats that are not bars away from it
	tm.Beats = nil
	shots, _, err := BuildFromMap(Options{AudioSeconds: 60, Timing: tm, MinPieceSeconds: 4, MaxPieceSeconds: 8})
	if err != nil {
		t.Fatal(err)
	}
	onset := 0
	for _, sh := range shots {
		if sh.Cut == CutOnset {
			onset++
			if sh.Start < 17 || sh.Start > 25 {
				t.Errorf("a cut at the voice onset %.2f outside the doubtful stretch", sh.Start)
			}
		}
	}
	if onset == 0 {
		t.Errorf("no cut used a voice onset: %+v", shots)
	}
}

func TestBuildFromMapWithWordsNeverComparedCutsAsBefore(t *testing.T) {
	tm := doubtfulSong()
	tm.Checked = false
	for i := range tm.Words {
		tm.Words[i].Doubt = ""
	}
	_, rep, err := BuildFromMap(Options{AudioSeconds: 60, Timing: tm})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.NotHeard) != 0 || rep.Doubtful != 0 {
		t.Errorf("%+v", rep)
	}
}

func waysSong() *Timing {
	tm := doubtfulSong()
	tm.Checked = false
	tm.Onsets = nil
	for i := range tm.Words {
		tm.Words[i].Doubt = ""
	}
	tm.Sections = []Span{{"Verse", 0, 20}, {"Chorus", 20, 40}, {"Verse", 40, 60}}
	return tm
}

func TestWaysOfCutting(t *testing.T) {
	// one piece per sung line: the intro, then a piece that starts at every line
	shots, rep, err := BuildFromMap(Options{AudioSeconds: 60, Timing: waysSong(), Way: WayLine})
	if err != nil {
		t.Fatal(err)
	}
	if len(shots) != 12 || rep.Min != 0 || rep.Max != 0 {
		t.Fatalf("line: %d shots, %+v", len(shots), rep)
	}
	for i, sh := range shots[1:] {
		if want := 2 + float64(i)*5; sh.Cut != CutLine || math.Abs(sh.Start-want) > 1e-9 {
			t.Errorf("line shot %d starts at %.2f (%s), want %.2f", i+1, sh.Start, sh.Cut, want)
		}
	}

	// one per section
	shots, _, err = BuildFromMap(Options{AudioSeconds: 60, Timing: waysSong(), Way: WaySection})
	if err != nil || len(shots) != 3 || shots[1].Start != 20 || shots[2].Start != 40 || shots[1].Section != "Chorus" {
		t.Fatalf("section: %v %+v", err, shots)
	}

	// every 12.2 seconds, on the nearest beat (the beats are every half second)
	shots, _, err = BuildFromMap(Options{AudioSeconds: 60, Timing: waysSong(), Way: WayFixed, EverySeconds: 12.2})
	if err != nil {
		t.Fatal(err)
	}
	if len(shots) != 5 {
		t.Fatalf("fixed: %d shots", len(shots))
	}
	for i, sh := range shots[1:] {
		at := float64(i+1) * 12.2
		if math.Abs(sh.Start-at) > 0.26 || math.Mod(sh.Start, 0.5) != 0 || sh.Cut != CutBeat {
			t.Errorf("fixed shot %d starts at %.3f (%s) for %.2f", i+1, sh.Start, sh.Cut, at)
		}
	}
	if _, _, err := BuildFromMap(Options{AudioSeconds: 60, Timing: waysSong(), Way: WayFixed}); err == nil {
		t.Error("the fixed way without a length was accepted")
	}
	if _, _, err := BuildFromMap(Options{AudioSeconds: 60, Timing: waysSong(), Way: "random"}); err == nil {
		t.Error("an unknown way was accepted")
	}

	// the limits of the auto way do not apply to the others, and auto still does what it did
	auto, rep, err := BuildFromMap(Options{AudioSeconds: 60, Timing: waysSong(), Way: WayAuto})
	if err != nil || rep.Min != DefaultMinPieceSeconds || rep.Max != DefaultMaxPieceSeconds || len(auto) < 8 {
		t.Errorf("auto: %v %+v %d", err, rep, len(auto))
	}
}

func TestOnsetChanceIsTheShareOfTheSongNearAStartOfTheVoice(t *testing.T) {
	// two onsets 10 s apart in a 100 s song: 1 s of the song around each (0.5 either side)
	if got := onsetChance([]float64{20, 30}, 100); got < 0.0199 || got > 0.0201 {
		t.Errorf("%v", got)
	}
	// windows that overlap are counted once; the ones at the edges are cut by the song
	if got := onsetChance([]float64{0, 0.5}, 10); got < 0.0999 || got > 0.1001 {
		t.Errorf("overlapping and at the start: %v", got)
	}
	if onsetChance(nil, 10) != 0 || onsetChance([]float64{1}, 0) != 0 {
		t.Error("a song with no onsets or no length")
	}
}
