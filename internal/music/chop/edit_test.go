package chop

import (
	"context"
	"crypto/sha256"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/music/videoclip"
	"veritmo/internal/platform/runner"
)

func chopped(t *testing.T) (song, dir string, m Manifest) {
	t.Helper()
	needFFmpeg(t)
	song = songFile(t, 40)
	dir = filepath.Join(t.TempDir(), "pieces")
	m, err := Chop(context.Background(), Options{Audio: song, Dir: dir, Timing: heardTiming(40), Run: runner.NewExecRunner(), Size: "320x180"})
	if err != nil {
		t.Fatal(err)
	}
	return song, dir, m
}

// fileSums is the hash and the modification time of every file of the folder.
func fileSums(t *testing.T, dir string) map[string][2]string {
	t.Helper()
	out := map[string][2]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		fi, _ := e.Info()
		sum := sha256.Sum256(raw)
		out[e.Name()] = [2]string{string(sum[:]), fi.ModTime().String()}
	}
	return out
}

func edit(t *testing.T, song, dir string, op EditOp) (Manifest, []string) {
	t.Helper()
	m, wrote, err := Edit(context.Background(), Options{Audio: song, Dir: dir, Timing: heardTiming(40), Run: runner.NewExecRunner()}, op)
	if err != nil {
		t.Fatalf("%+v: %v", op, err)
	}
	if !m.Checks.Samples || !m.Checks.WAVs || m.Checks.MP4s != "ok" || m.Checks.Preview != "ok" {
		t.Fatalf("%+v: checks %+v", op, m.Checks)
	}
	// the pieces still cover the song with no gap and no overlap
	prev := 0
	for i, p := range m.Pieces {
		if p.N != i+1 || p.FromSample != prev || p.ToSample <= p.FromSample {
			t.Fatalf("%+v: piece %d runs %d-%d after %d", op, p.N, p.FromSample, p.ToSample, prev)
		}
		prev = p.ToSample
	}
	if prev != m.Samples {
		t.Fatalf("%+v: the pieces end at %d, the song at %d", op, prev, m.Samples)
	}
	if got := readPieces(t, dir); len(got.Pieces) != len(m.Pieces) || !got.Cut.Edited {
		t.Fatalf("%+v: pieces.json: %d pieces, edited %v", op, len(got.Pieces), got.Cut.Edited)
	}
	return m, wrote
}

func TestEditSplitRewritesOnlyThePiecesItTouched(t *testing.T) {
	song, dir, m := chopped(t)
	before := fileSums(t, dir)
	target := m.Pieces[2] // piece 3
	word := target.Words[1]
	at := word.Start + 0.2 // near a word's start: the cut goes to it
	got, wrote := edit(t, song, dir, EditOp{Op: OpSplit, Piece: 3, At: at})
	if len(got.Pieces) != len(m.Pieces)+1 {
		t.Fatalf("%d pieces after the split of %d", len(got.Pieces), len(m.Pieces))
	}
	a, b := got.Pieces[2], got.Pieces[3]
	if a.FromSample != target.FromSample || b.ToSample != target.ToSample || a.ToSample != b.FromSample {
		t.Fatalf("the halves %d-%d and %d-%d do not make piece 3 (%d-%d)", a.FromSample, a.ToSample, b.FromSample, b.ToSample, target.FromSample, target.ToSample)
	}
	if b.Cut != CutHand || !b.Snapped || b.Start > word.Start+1e-9 || word.Start-b.Start > 0.04+1e-9 {
		t.Errorf("the new cut: %+v (the word starts at %.3f)", b, word.Start)
	}
	if a.FromSample%1764 != 0 || b.FromSample%1764 != 0 {
		t.Errorf("the cut is not on the frame grid: %d", b.FromSample)
	}
	if b.Words[0].Start < b.Start-1e-9 || len(a.Words)+len(b.Words) != len(target.Words) {
		t.Errorf("the words of the halves: %d + %d for %d", len(a.Words), len(b.Words), len(target.Words))
	}
	// pieces 1 and 2 were not touched at all; the later ones moved to their new number with the same content
	after := fileSums(t, dir)
	for _, f := range []string{"001.mp4", "001.wav", "002.mp4", "002.wav"} {
		if before[f] != after[f] {
			t.Errorf("%s was written again", f)
		}
	}
	for i := 3; i < len(m.Pieces); i++ { // old piece i+1 is now piece i+2
		for _, ext := range []string{"mp4", "wav"} {
			old := filepath.Base(m.Pieces[i].File)
			old = old[:3] + "." + ext
			nw := got.Pieces[i+1].File[:3] + "." + ext
			if before[old][0] != after[nw][0] {
				t.Errorf("%s did not become %s unchanged", old, nw)
			}
		}
	}
	// what it wrote: the two halves, the preview and pieces.json
	want := map[string]bool{"003.mp4": true, "003.wav": true, "004.mp4": true, "004.wav": true, PreviewFile: true, ManifestFile: true}
	if len(wrote) != len(want) {
		t.Errorf("wrote %v", wrote)
	}
	for _, f := range wrote {
		if !want[f] {
			t.Errorf("wrote %s", f)
		}
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "*.mp4")); len(matches) != len(got.Pieces) {
		t.Errorf("%d MP4s for %d pieces: %v", len(matches), len(got.Pieces), matches)
	}
}

func TestEditJoinDeleteCutAndMove(t *testing.T) {
	song, dir, m := chopped(t)
	// join piece 3 with 4 and delete the cut that starts piece 4 of the original: the same thing
	joined, _ := edit(t, song, dir, EditOp{Op: OpJoin, Piece: 3})
	if len(joined.Pieces) != len(m.Pieces)-1 || joined.Pieces[2].FromSample != m.Pieces[2].FromSample || joined.Pieces[2].ToSample != m.Pieces[3].ToSample {
		t.Fatalf("join: %d pieces, piece 3 %d-%d", len(joined.Pieces), joined.Pieces[2].FromSample, joined.Pieces[2].ToSample)
	}
	if len(joined.Pieces[2].Words) != len(m.Pieces[2].Words)+len(m.Pieces[3].Words) {
		t.Errorf("the joined piece has %d words", len(joined.Pieces[2].Words))
	}
	_, dir2, _ := chopped(t)
	deleted, _ := edit(t, song, dir2, EditOp{Op: OpDeleteCut, Piece: 4})
	for i := range joined.Pieces {
		if deleted.Pieces[i].FromSample != joined.Pieces[i].FromSample || deleted.Pieces[i].ToSample != joined.Pieces[i].ToSample {
			t.Fatalf("delete_cut and join differ at piece %d", i+1)
		}
	}

	// move the start of piece 5 half a second later, with no snapping: only pieces 4 and 5 are written again
	_, dir3, m3 := chopped(t)
	before := fileSums(t, dir3)
	at := m3.Pieces[4].Start + 0.52
	moved, wrote := edit(t, song, dir3, EditOp{Op: OpMove, Piece: 5, At: at, NoSnap: true})
	p := moved.Pieces[4]
	if len(moved.Pieces) != len(m3.Pieces) || p.Cut != CutHand || p.Snapped || math.Abs(p.Start-at) > 0.021 || p.FromSample%1764 != 0 {
		t.Fatalf("move: piece 5 %+v for %.3f", p, at)
	}
	after := fileSums(t, dir3)
	touched := map[string]bool{"004.mp4": true, "004.wav": true, "005.mp4": true, "005.wav": true, PreviewFile: true, ManifestFile: true}
	for f, sum := range after {
		if touched[f] || strings.HasPrefix(f, ".") {
			continue
		}
		if before[f] != sum {
			t.Errorf("%s changed", f)
		}
	}
	if len(wrote) != len(touched) {
		t.Errorf("wrote %v", wrote)
	}
}

func TestEditRefusesWhatCannotBeDone(t *testing.T) {
	song, dir, m := chopped(t)
	last := len(m.Pieces)
	for name, op := range map[string]EditOp{
		"no such piece":         {Op: OpJoin, Piece: last + 1},
		"join the last piece":   {Op: OpJoin, Piece: last},
		"delete the first cut":  {Op: OpDeleteCut, Piece: 1},
		"move the song's start": {Op: OpMove, Piece: 1, At: 1},
		"split outside":         {Op: OpSplit, Piece: 3, At: m.Pieces[5].Start + 0.3, NoSnap: true},
		"move past the next":    {Op: OpMove, Piece: 3, At: m.Pieces[3].End + 1, NoSnap: true},
		"outside the song":      {Op: OpSplit, Piece: 3, At: 99},
		"unknown":               {Op: "nudge", Piece: 3},
	} {
		before := fileSums(t, dir)
		if _, _, err := Edit(context.Background(), Options{Audio: song, Dir: dir, Run: runner.NewExecRunner()}, op); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if after := fileSums(t, dir); len(after) != len(before) {
			t.Errorf("%s: the folder changed", name)
		}
	}
	// another song than the one the pieces were cut from
	other := songFile(t, 30)
	if _, _, err := Edit(context.Background(), Options{Audio: other, Dir: dir, Run: runner.NewExecRunner()}, EditOp{Op: OpJoin, Piece: 2}); err == nil || !strings.Contains(err.Error(), "not the song") {
		t.Errorf("another song: %v", err)
	}
	if _, _, err := Edit(context.Background(), Options{Audio: song, Dir: t.TempDir(), Run: runner.NewExecRunner()}, EditOp{Op: OpJoin, Piece: 2}); err == nil {
		t.Error("a folder with no pieces was accepted")
	}
}

// Hand cuts are kept when the song is chopped again with another way only if the user asks.
func TestChopAgainKeepsHandCutsOnlyWhenAsked(t *testing.T) {
	song, dir, _ := chopped(t)
	edited, _ := edit(t, song, dir, EditOp{Op: OpSplit, Piece: 3, At: 14.3, NoSnap: true})
	hand := edited.Pieces[3].Start
	if hand := HandCuts(dir); len(hand) != 1 || math.Abs(hand[0]-edited.Pieces[3].Start) > 1e-9 {
		t.Fatalf("hand cuts: %v", hand)
	}
	run := func(keep []float64) Manifest {
		m, err := Chop(context.Background(), Options{Audio: song, Dir: dir, Timing: heardTiming(40), Run: runner.NewExecRunner(), Size: "320x180", Way: videoclip.WayLine, KeepCuts: keep})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	plain := run(nil)
	for _, p := range plain.Pieces {
		if p.Cut == CutHand {
			t.Errorf("without asking, piece %d is still a hand cut", p.N)
		}
	}
	if plain.Cut.Way != "line" || plain.Cut.Edited {
		t.Errorf("the way: %+v", plain.Cut)
	}
	kept := run([]float64{hand})
	found := false
	for _, p := range kept.Pieces {
		if p.Cut == CutHand && math.Abs(p.Start-hand) < 0.05 {
			found = true
		}
	}
	if !found {
		t.Errorf("the hand cut at %.3f was not kept: %+v", hand, kept.Cut.Kinds)
	}
	if !kept.Checks.WAVs || kept.Checks.Preview != "ok" {
		t.Errorf("checks: %+v", kept.Checks)
	}
	// and the words are in exactly one piece
	n := 0
	for _, p := range kept.Pieces {
		n += len(p.Words)
	}
	if n != len(heardTiming(40).Words) {
		t.Errorf("%d words", n)
	}
}
