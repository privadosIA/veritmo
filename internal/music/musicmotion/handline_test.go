package musicmotion

import (
	"slices"
	"testing"
)

// A line written by hand comes in word by word over its time, each word as long as it is to say.
func TestAHandWrittenLineIsSharedOutWordByWord(t *testing.T) {
	got := spread("the neon writes  your name", 2, 4.4)
	var texts []string
	for i, w := range got {
		texts = append(texts, w.Text)
		if w.End <= w.Start || i > 0 && w.Start != got[i-1].End {
			t.Errorf("%q runs from %v to %v", w.Text, w.Start, w.End)
		}
	}
	if !slices.Equal(texts, []string{"the", "neon", "writes", "your", "name"}) || got[0].Start != 2 || got[4].End != 4.4 {
		t.Fatalf("%+v", got)
	}
	if long, short := got[2].End-got[2].Start, got[0].End-got[0].Start; long <= short {
		t.Errorf("writes takes %v and the takes %v", long, short)
	}
}

// The accent is on the keyword of a hand-written line while it says it, and on no word when it does not; neither is refused.
func TestTheAccentOfAHandWrittenLine(t *testing.T) {
	spec := ProjectSpec{Map: testMap(), Design: good(), Cat: Catalog{Builtin: BuiltinParts()}, Width: 640, Height: 360}
	for keyword, want := range map[string]int{"name": 4, "banana": -1, "": -1} {
		p := Piece{ID: "p1", Start: 0, End: 10, Part: FilmCopyPart, Lines: []ScriptLine{{Text: "the neon writes your name", Start: 1, End: 4, Keyword: keyword}}}
		sc, _, err := sceneFor(p, spec)
		if err != nil {
			t.Fatal(err)
		}
		if l := sc.Lines[0]; l.Keyword != want || len(l.Words) != 5 {
			t.Errorf("%q: the accent is on word %d of %d", keyword, l.Keyword, len(l.Words))
		}
	}
	s := testScript()
	s.Pieces[0].Lines[0] = ScriptLine{Text: "otra cosa", Start: 1, End: 3, Keyword: "banana"}
	if err := s.Validate(spec.Cat, testMap(), good()); err != nil {
		t.Error("a keyword that left a hand-written line: ", err)
	}
}
