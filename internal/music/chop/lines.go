package chop

// lines.go: correcting by hand the lines of a chopped song. The person hears a piece and sees that a written line was never sung, was sung otherwise, or
// that a sung line is not in the lyrics: they edit its text, delete it or add one. The correction changes the words of the piece (and so its lines, its
// doubt, and the karaoke and subtitles made from it) and is kept in LinesFile next to pieces.json, so that a later chop that keeps the edits puts it back
// and the cuts moved by hand (Edit) keep it. Only pieces.json and LinesFile are written: the pieces' files do not change.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"veritmo/internal/music/videoclip"
)

// LinesFile is the file, next to pieces.json, that keeps the corrections of the lines.
const LinesFile = "lines.json"

// What can be done to the lines (LinesOp.Op).
const (
	// OpEditLine replaces the text of line Line of piece Piece.
	OpEditLine = "edit"
	// OpDeleteLine takes line Line out of piece Piece.
	OpDeleteLine = "delete"
	// OpAddLine puts a line with Text in piece Piece, after line After (0: before the first).
	OpAddLine = "add"
)

// MaxLineRunes is the longest text of a line.
const MaxLineRunes = 300

// addedLineBase is the number of the first line added by hand: written lines are numbered from 0, so these never meet one.
const addedLineBase = 1 << 20

// minAddedSeconds is the shortest time a line added without times can be given.
const minAddedSeconds = 0.3

// editEps is how close two times must be to be the same word of the song.
const editEps = 0.005

// LinesOp is one change to the lines of a chopped song.
type LinesOp struct {
	Op string `json:"op"`
	// Piece is the number of the piece (from 1) and Line the number of the line in it (from 1; edit and delete).
	Piece int `json:"piece"`
	Line  int `json:"line"`
	// After is the line of the piece the new one goes after (add; 0 puts it first) and Text its text (edit and add).
	After int    `json:"after"`
	Text  string `json:"text"`
	// Start and End are the times of an added line in seconds of the song; both or neither (without them it takes the gap between its neighbours).
	Start *float64 `json:"start"`
	End   *float64 `json:"end"`
}

// LineEdit is one correction as LinesFile keeps it: what was done to the words of Line (the number of the written line, or of an added one) that
// start in [From, To] seconds.
type LineEdit struct {
	Op   string  `json:"op"`
	Line int     `json:"line"`
	From float64 `json:"from"`
	To   float64 `json:"to"`
	Text string  `json:"text,omitempty"`
}

// ReadLineEdits reads the corrections of the chop in dir; none when there are none.
func ReadLineEdits(dir string) []LineEdit {
	raw, err := os.ReadFile(filepath.Join(dir, LinesFile))
	if err != nil {
		return nil
	}
	var f struct {
		Edits []LineEdit `json:"edits"`
	}
	if json.Unmarshal(raw, &f) != nil {
		return nil
	}
	return f.Edits
}

// saveLineEdits writes the corrections to LinesFile, or removes the file when there are none.
func saveLineEdits(dir string, edits []LineEdit) error {
	path := filepath.Join(dir, LinesFile)
	if len(edits) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("chop: %w", err)
		}
		return nil
	}
	raw, err := json.MarshalIndent(struct {
		Edits []LineEdit `json:"edits"`
	}{edits}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("chop: %w", err)
	}
	return nil
}

// splitWords is the words of a line's text, whitespace-separated.
func splitWords(text string) []string { return strings.Fields(text) }

// spread makes the words of text with their times shared out over [from, to] in proportion to their letters.
func spread(text string, line int, from, to float64) []videoclip.Word {
	fields := splitWords(text)
	total := 0
	for _, f := range fields {
		total += utf8.RuneCountInString(f)
	}
	out := make([]videoclip.Word, 0, len(fields))
	done := 0
	for i, f := range fields {
		start := from + (to-from)*float64(done)/float64(total)
		done += utf8.RuneCountInString(f)
		end := from + (to-from)*float64(done)/float64(total)
		if i == len(fields)-1 {
			end = to
		}
		out = append(out, videoclip.Word{Text: f, Start: round3(start), End: round3(end), Line: line, Edited: true})
	}
	if len(out) > 0 {
		out[0].Start, out[len(out)-1].End = from, to
	}
	return out
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// allWords are the words of all the shots, in order.
func allWords(shots []videoclip.Shot) []videoclip.Word {
	var out []videoclip.Word
	for _, s := range shots {
		out = append(out, s.Words...)
	}
	return out
}

// inRange says a word starts within [from, to] of a correction.
func inRange(w videoclip.Word, c LineEdit) bool {
	return w.Line == c.Line && w.Start >= c.From-editEps && w.Start <= c.To+editEps
}

// applyLineEdits puts the corrections over the words of a song: the words of a corrected line become the new text, those of a deleted one go, and
// an added line comes in at its time.
func applyLineEdits(words []videoclip.Word, edits []LineEdit) []videoclip.Word {
	out := append([]videoclip.Word{}, words...)
	for _, c := range edits {
		switch c.Op {
		case OpEditLine, OpDeleteLine:
			var next []videoclip.Word
			placed := false
			for _, w := range out {
				if !inRange(w, c) {
					next = append(next, w)
					continue
				}
				if c.Op == OpEditLine && !placed {
					next = append(next, spread(c.Text, c.Line, c.From, c.To)...)
					placed = true
				}
			}
			out = next
		case OpAddLine:
			out = insertWords(out, spread(c.Text, c.Line, c.From, c.To))
		}
	}
	return out
}

// insertWords puts a line's words in the list at their time, after the words that start no later than the first of them.
func insertWords(words, add []videoclip.Word) []videoclip.Word {
	if len(add) == 0 {
		return words
	}
	at := len(words)
	for i, w := range words {
		if w.Start > add[0].Start+editEps {
			at = i
			break
		}
	}
	out := append([]videoclip.Word{}, words[:at]...)
	out = append(out, add...)
	return append(out, words[at:]...)
}

// withLineEdits is the shots with the corrections put over their words. The words of the song are all given to the first shot (the pieces take the
// words by time, not by shot) and no shot is doubtful by itself any more: a piece is doubtful when a word of it is.
func withLineEdits(shots []videoclip.Shot, edits []LineEdit) []videoclip.Shot {
	words := applyLineEdits(allWords(shots), edits)
	out := make([]videoclip.Shot, len(shots))
	copy(out, shots)
	for i := range out {
		out[i].Words, out[i].Doubtful = nil, false
	}
	if len(out) > 0 {
		out[0].Words = words
	}
	return out
}

// settleNotHeard drops from the lines that were not sung as written those the person has put right or deleted (no word of them is doubtful any more),
// and the note about them when none is left.
func settleNotHeard(list []videoclip.NotHeard, notes []string, words []videoclip.Word) ([]videoclip.NotHeard, []string) {
	doubtful := map[int]bool{}
	for _, w := range words {
		if w.Doubt != "" {
			doubtful[w.Line] = true
		}
	}
	var keep []videoclip.NotHeard
	for _, n := range list {
		if doubtful[n.Line] {
			keep = append(keep, n)
		}
	}
	if len(keep) == len(list) {
		return list, notes
	}
	var out []string
	for _, n := range notes {
		if strings.HasPrefix(n, "lines ") && strings.Contains(n, "were not heard as written") {
			continue
		}
		out = append(out, n)
	}
	if len(keep) > 0 {
		out = append(out, notHeardNote(keep, 0))
	}
	return keep, out
}

// lineGroup is the words [a, b) of a piece that make up one of its lines (the same written line, one after the other).
type lineGroup struct{ a, b int }

func groupsOf(words []videoclip.Word) []lineGroup {
	var out []lineGroup
	for i, w := range words {
		if i == 0 || w.Line != words[i-1].Line {
			out = append(out, lineGroup{a: i})
		}
		out[len(out)-1].b = i + 1
	}
	return out
}

// EditLines applies one correction to the lines of the chop in dir and writes pieces.json and LinesFile again. It gives back the manifest.
func EditLines(dir string, op LinesOp) (Manifest, error) {
	m, err := ReadManifest(dir)
	if err != nil {
		return Manifest{}, err
	}
	n := op.Piece
	if n < 1 || n > len(m.Pieces) {
		return Manifest{}, fmt.Errorf("chop: there is no piece %d (the song has %d)", n, len(m.Pieces))
	}
	p := &m.Pieces[n-1]
	text := strings.Join(splitWords(op.Text), " ")
	edits := ReadLineEdits(dir)
	groups := groupsOf(p.Words)
	switch op.Op {
	case OpEditLine, OpDeleteLine:
		if op.Line < 1 || op.Line > len(groups) {
			return Manifest{}, fmt.Errorf("chop: piece %d has no line %d (it has %d)", n, op.Line, len(groups))
		}
		g := groups[op.Line-1]
		first, last := p.Words[g.a], p.Words[g.b-1]
		c := LineEdit{Op: op.Op, Line: first.Line, From: first.Start, To: last.End}
		if op.Op == OpEditLine {
			if err := checkText(text); err != nil {
				return Manifest{}, err
			}
			c.Text = text
			p.Words = append(append(append([]videoclip.Word{}, p.Words[:g.a]...), spread(text, first.Line, c.From, c.To)...), p.Words[g.b:]...)
		} else {
			p.Words = append(append([]videoclip.Word{}, p.Words[:g.a]...), p.Words[g.b:]...)
		}
		edits = keepEdit(edits, c)
	case OpAddLine:
		if err := checkText(text); err != nil {
			return Manifest{}, err
		}
		if op.After < 0 || op.After > len(groups) {
			return Manifest{}, fmt.Errorf("chop: piece %d has no line %d to go after (it has %d)", n, op.After, len(groups))
		}
		from, to, err := addedTimes(*p, groups, op)
		if err != nil {
			return Manifest{}, err
		}
		id := addedLineBase
		for _, e := range edits {
			if e.Line >= id {
				id = e.Line + 1
			}
		}
		add := spread(text, id, from, to)
		if len(add) == 0 {
			return Manifest{}, fmt.Errorf("chop: the text of the line is empty")
		}
		p.Words = insertWords(p.Words, add)
		edits = append(edits, LineEdit{Op: OpAddLine, Line: id, From: from, To: to, Text: text})
	default:
		return Manifest{}, fmt.Errorf("chop: the change %q must be edit, delete or add", op.Op)
	}
	checked := false
	for _, q := range m.Pieces {
		for _, l := range q.Lines {
			checked = checked || l.Heard != ""
		}
	}
	p.Lines = linesOf(p.Words, checked)
	p.Doubtful = anyDoubt(p.Words)
	var all []videoclip.Word
	for _, q := range m.Pieces {
		all = append(all, q.Words...)
	}
	m.Cut.NotHeard, m.Cut.Notes = settleNotHeard(m.Cut.NotHeard, m.Cut.Notes, all)
	m.Cut.LinesEdited = len(edits) > 0
	if err := saveLineEdits(dir, edits); err != nil {
		return Manifest{}, err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return Manifest{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), append(raw, '\n'), 0o644); err != nil {
		return Manifest{}, fmt.Errorf("chop: %w", err)
	}
	return m, nil
}

func checkText(text string) error {
	if text == "" {
		return fmt.Errorf("chop: the text of the line is empty")
	}
	if utf8.RuneCountInString(text) > MaxLineRunes {
		return fmt.Errorf("chop: the text of the line is longer than %d letters", MaxLineRunes)
	}
	return nil
}

// addedTimes are the times of a line added after line op.After of the piece: those asked for, or the gap between its neighbours.
func addedTimes(p Piece, groups []lineGroup, op LinesOp) (float64, float64, error) {
	if (op.Start == nil) != (op.End == nil) {
		return 0, 0, fmt.Errorf("chop: give both start and end of the new line, or neither")
	}
	if op.Start != nil {
		from, to := *op.Start, *op.End
		if math.IsNaN(from) || math.IsNaN(to) || from < p.Start-editEps || to > p.End+editEps || to <= from {
			return 0, 0, fmt.Errorf("chop: the new line must start and end inside piece %d (%.3f to %.3f s)", p.N, p.Start, p.End)
		}
		return from, to, nil
	}
	lo, hi := p.Start, p.End
	if op.After > 0 {
		lo = p.Words[groups[op.After-1].b-1].End
	}
	if op.After < len(groups) {
		hi = p.Words[groups[op.After].a].Start
	}
	if hi-lo < minAddedSeconds {
		return 0, 0, fmt.Errorf("chop: there is no room for a line there (%.2f s between its neighbours): give its start and end", hi-lo)
	}
	return lo, hi, nil
}

// keepEdit puts a correction in the list: one that is about the same words replaces the one before (an added line that is deleted is just forgotten).
func keepEdit(list []LineEdit, c LineEdit) []LineEdit {
	var out []LineEdit
	added := false
	for _, e := range list {
		if e.Line == c.Line && math.Abs(e.From-c.From) <= editEps {
			if e.Op == OpAddLine {
				added = true
				if c.Op == OpEditLine { // the added line has its new text
					e.Text = c.Text
					out = append(out, e)
				}
				continue
			}
			continue
		}
		out = append(out, e)
	}
	if added {
		return out
	}
	return append(out, c)
}
