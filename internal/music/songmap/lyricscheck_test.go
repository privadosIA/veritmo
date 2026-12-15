package songmap

import (
	"testing"

	"veritmo/internal/music/videoclip"
)

// words makes n words of a line from t, each d seconds long; matched of them (the first ones) are marked as heard.
func lineWords(line, n, matched int, t, d float64) []Word {
	var out []Word
	for i := 0; i < n; i++ {
		out = append(out, Word{Text: "palabra", Start: t + float64(i)*d, End: t + float64(i)*d + d, Line: line, Heard: i < matched})
	}
	return out
}

// A song like "El faro": the model sang some lines as written, skipped two and squeezed them in a breath, and sang half of another.
func TestCheckLinesTellsWhatWasSungAsWritten(t *testing.T) {
	var words []Word
	words = append(words, lineWords(0, 6, 6, 10, 0.5)...)    // sung as written
	words = append(words, lineWords(1, 7, 0, 20.4, 0.04)...) // skipped: its words squeezed into 0.3 s
	words = append(words, lineWords(2, 5, 0, 30, 0.8)...)    // skipped, with room: nothing heard
	words = append(words, lineWords(3, 6, 3, 40, 0.5)...)    // half heard
	words = append(words, lineWords(4, 8, 8, 50, 0.1)...)    // every word heard but placed at 10 words a second
	words = append(words, lineWords(5, 5, 4, 60, 0.6)...)    // four of five heard
	m := Map{Words: words, WordsSource: SourceHeard}
	want := []struct {
		heard    string
		squeezed bool
	}{{HeardYes, false}, {HeardMissing, true}, {HeardMissing, false}, {HeardDoubtful, false}, {HeardDoubtful, true}, {HeardYes, false}}
	got := m.CheckLines()
	if len(got) != len(want) {
		t.Fatalf("%d lines checked: %+v", len(got), got)
	}
	for i, w := range want {
		if got[i].Line != i || got[i].Heard != w.heard || got[i].Squeezed != w.squeezed {
			t.Errorf("line %d: %+v, want %s squeezed=%v", i, got[i], w.heard, w.squeezed)
		}
	}

	// the cutting reads the verdicts through the timing
	tm := m.Timing()
	if !tm.Checked {
		t.Fatal("the timing says its words were not compared")
	}
	wantDoubt := map[int]string{1: videoclip.DoubtMissing, 2: videoclip.DoubtMissing, 3: videoclip.DoubtDoubtful, 4: videoclip.DoubtSqueezed}
	for _, w := range tm.Words {
		if w.Doubt != wantDoubt[w.Line] {
			t.Errorf("a word of line %d has doubt %q, want %q", w.Line, w.Doubt, wantDoubt[w.Line])
		}
	}
}

func TestCheckLinesHasNothingToCheckWithoutHeardWords(t *testing.T) {
	words := lineWords(0, 4, 0, 5, 0.4)
	for name, m := range map[string]Map{
		"spread over the lyrics": {Words: words, WordsSource: SourceEstimated, WordsEstimated: true},
		"put right by hand":      {Words: words, WordsSource: SourceEdited},
		"no words":               {WordsSource: SourceHeard},
	} {
		if got := m.CheckLines(); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
		if m.Timing().Checked {
			t.Errorf("%s: the timing says its words were compared", name)
		}
	}
}

func TestSyllablesOf(t *testing.T) {
	for w, want := range map[string]int{"faro": 2, "ilumina": 4, "luz": 1, "miedos": 2, "rain": 1, "melody": 3, "—": 1} {
		if got := syllablesOf(w); got != want {
			t.Errorf("%s: %d, want %d", w, got, want)
		}
	}
}
