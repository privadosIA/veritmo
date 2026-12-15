package chop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/music/videoclip"
)

// writeLinesManifest writes a chop of two pieces: piece 1 has lines 0 (heard) and 1 (missing, a guess), piece 2 has line 2.
func writeLinesManifest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	w := func(text string, start, end float64, line int, doubt string) videoclip.Word {
		return videoclip.Word{Text: text, Start: start, End: end, Line: line, Doubt: doubt}
	}
	p1 := Piece{N: 1, File: "001.mp4", Audio: "001.wav", Start: 0, End: 6, Seconds: 6, Doubtful: true,
		Words: []videoclip.Word{w("hello", 0.5, 1, 0, ""), w("world", 1, 2, 0, ""), w("ghost", 3, 3.5, 1, "missing"), w("line", 3.5, 4, 1, "missing")}}
	p1.Lines = linesOf(p1.Words, true)
	p2 := Piece{N: 2, File: "002.mp4", Audio: "002.wav", Start: 6, End: 12, Seconds: 6,
		Words: []videoclip.Word{w("again", 7, 8, 2, "")}}
	p2.Lines = linesOf(p2.Words, true)
	m := Manifest{Version: Version, Song: "song.wav", Seconds: 12, Cut: Cut{By: "song_map",
		NotHeard: []videoclip.NotHeard{{Line: 1, Text: "ghost line", Heard: "missing", Start: 3, End: 4}},
		Notes:    []string{notHeardNote([]videoclip.NotHeard{{Line: 1, Heard: "missing"}}, 1), "another note"}}, Pieces: []Piece{p1, p2}}
	raw, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestEditLinesDeleteRemovesTheUnsungLine(t *testing.T) {
	dir := writeLinesManifest(t)
	m, err := EditLines(dir, LinesOp{Op: OpDeleteLine, Piece: 1, Line: 2})
	if err != nil {
		t.Fatal(err)
	}
	p := m.Pieces[0]
	if len(p.Lines) != 1 || p.Lines[0].Text != "hello world" || len(p.Words) != 2 {
		t.Fatalf("the line should be gone: %+v", p.Lines)
	}
	if p.Doubtful || len(m.Cut.NotHeard) != 0 || !m.Cut.LinesEdited {
		t.Fatalf("the piece is no longer doubtful: doubtful=%v not_heard=%v edited=%v", p.Doubtful, m.Cut.NotHeard, m.Cut.LinesEdited)
	}
	if len(m.Cut.Notes) != 1 || m.Cut.Notes[0] != "another note" {
		t.Fatalf("the note about the line is gone: %v", m.Cut.Notes)
	}
	// the cuts and the other piece did not change
	if p.Start != 0 || p.End != 6 || len(m.Pieces[1].Lines) != 1 {
		t.Fatalf("nothing else changes: %+v", m.Pieces)
	}
	if edits := ReadLineEdits(dir); len(edits) != 1 || edits[0].Op != OpDeleteLine || edits[0].Line != 1 {
		t.Fatalf("the deletion is kept: %+v", edits)
	}
}

func TestEditLinesEditSpreadsTheWordsInsideTheLine(t *testing.T) {
	dir := writeLinesManifest(t)
	m, err := EditLines(dir, LinesOp{Op: OpEditLine, Piece: 1, Line: 2, Text: "  a  real\nline "})
	if err != nil {
		t.Fatal(err)
	}
	p := m.Pieces[0]
	l := p.Lines[1]
	if l.Text != "a real line" || !l.Edited || l.Heard != "yes" || l.Start != 3 || l.End != 4 {
		t.Fatalf("line: %+v", l)
	}
	words := p.Words[2:]
	if len(words) != 3 || words[0].Start != 3 || words[2].End != 4 || !words[1].Edited || words[0].Doubt != "" {
		t.Fatalf("words: %+v", words)
	}
	for i := 1; i < len(words); i++ {
		if words[i].Start != words[i-1].End || words[i].End <= words[i].Start {
			t.Fatalf("the words follow one another: %+v", words)
		}
	}
	if p.Doubtful {
		t.Fatal("a corrected line is not doubtful")
	}
	// edited again: the correction is replaced, not stacked
	if _, err := EditLines(dir, LinesOp{Op: OpEditLine, Piece: 1, Line: 2, Text: "second try"}); err != nil {
		t.Fatal(err)
	}
	edits := ReadLineEdits(dir)
	if len(edits) != 1 || edits[0].Text != "second try" {
		t.Fatalf("edits: %+v", edits)
	}
}

func TestEditLinesAddTakesTheGapOrTheGivenTimes(t *testing.T) {
	dir := writeLinesManifest(t)
	m, err := EditLines(dir, LinesOp{Op: OpAddLine, Piece: 1, After: 1, Text: "sung but not written"})
	if err != nil {
		t.Fatal(err)
	}
	p := m.Pieces[0]
	if len(p.Lines) != 3 || p.Lines[1].Text != "sung but not written" || !p.Lines[1].Edited || p.Lines[1].Start != 2 || p.Lines[1].End != 3 {
		t.Fatalf("lines: %+v", p.Lines)
	}
	s, e := 4.5, 5.5
	m, err = EditLines(dir, LinesOp{Op: OpAddLine, Piece: 1, After: 3, Text: "last one", Start: &s, End: &e})
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Pieces[0].Lines; len(got) != 4 || got[3].Text != "last one" || got[3].Start != 4.5 {
		t.Fatalf("lines: %+v", got)
	}
	edits := ReadLineEdits(dir)
	if len(edits) != 2 || edits[0].Line == edits[1].Line || edits[0].Line < addedLineBase {
		t.Fatalf("the added lines have their own numbers: %+v", edits)
	}
	// deleting an added line forgets it
	if _, err := EditLines(dir, LinesOp{Op: OpDeleteLine, Piece: 1, Line: 2}); err != nil {
		t.Fatal(err)
	}
	if edits := ReadLineEdits(dir); len(edits) != 1 {
		t.Fatalf("the added line is forgotten: %+v", edits)
	}
}

func TestEditLinesRefuses(t *testing.T) {
	dir := writeLinesManifest(t)
	two := 2.0
	for name, op := range map[string]LinesOp{
		"piece":      {Op: OpEditLine, Piece: 3, Line: 1, Text: "x"},
		"line":       {Op: OpDeleteLine, Piece: 1, Line: 3},
		"empty":      {Op: OpEditLine, Piece: 1, Line: 1, Text: "  \n "},
		"long":       {Op: OpEditLine, Piece: 1, Line: 1, Text: strings.Repeat("a", MaxLineRunes+1)},
		"op":         {Op: "rename", Piece: 1, Line: 1},
		"after":      {Op: OpAddLine, Piece: 1, After: 5, Text: "x"},
		"one time":   {Op: OpAddLine, Piece: 1, After: 0, Text: "x", Start: &two},
		"outside":    {Op: OpAddLine, Piece: 1, After: 1, Text: "x", Start: &two, End: ptr(7)},
		"empty text": {Op: OpAddLine, Piece: 1, After: 1, Text: ""},
	} {
		if _, err := EditLines(dir, op); err == nil {
			t.Errorf("%s: should be refused", name)
		}
	}
	if edits := ReadLineEdits(dir); len(edits) != 0 {
		t.Fatalf("a refused change keeps nothing: %+v", edits)
	}
	// 1.0 s fits between lines 1 and 2; once a line takes it there is no room left
	if _, err := EditLines(dir, LinesOp{Op: OpAddLine, Piece: 1, After: 1, Text: "fills the gap", Start: ptr(2), End: ptr(2.9)}); err != nil {
		t.Fatal(err)
	}
	if _, err := EditLines(dir, LinesOp{Op: OpAddLine, Piece: 1, After: 2, Text: "x"}); err == nil {
		t.Fatal("0.1 s is no room for a line")
	}
}

func ptr(v float64) *float64 { return &v }

func TestLineEditsComeBackOnAnotherChop(t *testing.T) {
	dir := writeLinesManifest(t)
	before, _ := ReadManifest(dir)
	var words []videoclip.Word
	for _, p := range before.Pieces {
		for _, w := range p.Words {
			w.Edited = false
			words = append(words, w)
		}
	}
	if _, err := EditLines(dir, LinesOp{Op: OpEditLine, Piece: 1, Line: 1, Text: "hi there everyone"}); err != nil {
		t.Fatal(err)
	}
	if _, err := EditLines(dir, LinesOp{Op: OpDeleteLine, Piece: 1, Line: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := EditLines(dir, LinesOp{Op: OpAddLine, Piece: 2, After: 0, Text: "extra", Start: ptr(6.5), End: ptr(6.9)}); err != nil {
		t.Fatal(err)
	}
	// a chop that starts again from the lines as heard, and puts the kept corrections over them
	shots := withLineEdits([]videoclip.Shot{{Words: words[:2], Doubtful: true}, {Words: words[2:], Doubtful: true}}, ReadLineEdits(dir))
	got := shots[0].Words
	var texts []string
	for _, w := range got {
		texts = append(texts, w.Text)
	}
	if strings.Join(texts, " ") != "hi there everyone extra again" {
		t.Fatalf("words: %v", texts)
	}
	if shots[0].Doubtful || shots[1].Doubtful || len(shots[1].Words) != 0 {
		t.Fatalf("the shots: %+v", shots)
	}
	if _, notes := settleNotHeard([]videoclip.NotHeard{{Line: 1, Heard: "missing"}}, []string{notHeardNote(nil, 0)}, got); len(notes) != 0 {
		t.Fatalf("the note goes: %v", notes)
	}
}

func TestCutsMovedByHandKeepTheCorrectedLines(t *testing.T) {
	words := []videoclip.Word{{Text: "a", Start: 1, End: 2, Line: 0, Edited: true}, {Text: "b", Start: 2, End: 3, Line: 0, Edited: true}}
	lines := linesOf(words, false)
	if len(lines) != 1 || !lines[0].Edited || lines[0].Heard != "yes" {
		t.Fatalf("a corrected line stays corrected when the lines are made again: %+v", lines)
	}
}
