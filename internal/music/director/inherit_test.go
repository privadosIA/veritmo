package director

import (
	"testing"

	"veritmo/internal/music/chop"
)

func chopOf(pieces ...chop.Piece) chop.Manifest {
	for i := range pieces {
		pieces[i].N = i + 1
	}
	return chop.Manifest{Pieces: pieces}
}

func pc(from, to int, lines ...string) chop.Piece {
	p := chop.Piece{FromSample: from, ToSample: to}
	for _, l := range lines {
		p.Lines = append(p.Lines, chop.Line{Text: l})
	}
	return p
}

// A cut that moved a little (the end of the song once its silent tail was left out) is the same piece: it keeps the prompts of the piece it was. A piece whose
// lines changed, or that overlaps less than half, is a new one and has none; one the fallback wrote is not passed on.
func TestAPieceThatKeptItsLinesAndMovedItsCutsKeepsItsPrompts(t *testing.T) {
	old := chopOf(pc(0, 100, "a"), pc(100, 200, "b"), pc(200, 300, "c"), pc(300, 400, "d"), pc(400, 500, "e"), pc(500, 600))
	var d Direction
	for i, p := range old.Pieces {
		by := ByDirector
		if i == 3 {
			by = ByFallback
		}
		d.Set(p.FromSample, p.ToSample, Prompts{ImagePrompt: "image " + string(rune('a'+i)), By: by})
	}
	now := chopOf(
		pc(0, 100, "a"),   // the same limits: it has its own entry
		pc(100, 190, "b"), // moved a little
		pc(190, 300, "X"), // other lines
		pc(310, 400, "d"), // moved, but the old one was the fallback's
		pc(400, 470, "e"), // moved a little
	)
	got := d.Inherit(old, now)
	if len(got) != 2 || got[0] != 2 || got[1] != 5 {
		t.Fatalf("inherited pieces %v, want 2 and 5", got)
	}
	if p, _ := d.For(100, 190); p.ImagePrompt != "image b" {
		t.Errorf("piece 2 has %q", p.ImagePrompt)
	}
	if p, _ := d.For(400, 470); p.ImagePrompt != "image e" {
		t.Errorf("piece 5 has %q", p.ImagePrompt)
	}
	for _, lim := range [][2]int{{190, 300}, {310, 400}} {
		if _, ok := d.For(lim[0], lim[1]); ok {
			t.Errorf("the piece %v inherited prompts it should not have (other lines, or the fallback's)", lim)
		}
	}
	// the old limits keep theirs: if the cut goes back they are the piece's again
	if p, _ := d.For(100, 200); p.ImagePrompt != "image b" {
		t.Error("the prompts of the old limits were lost")
	}
	// the half-and-half case: a piece that was cut in two does not give its prompts to both halves
	half := chopOf(pc(0, 50, "a"), pc(50, 100, "a"))
	var d2 Direction
	d2.Set(0, 100, Prompts{ImagePrompt: "whole", By: ByDirector})
	if got := d2.Inherit(chopOf(pc(0, 100, "a")), half); len(got) != 0 {
		t.Errorf("a piece cut in two gave its prompts to %v", got)
	}
}
