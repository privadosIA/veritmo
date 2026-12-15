package chop

// edit.go: changing the cuts of a chopped song by hand. The user moves a cut, splits a piece at a time, joins two pieces or deletes a cut; the cut goes to
// the nearest word start or beat unless snapping is off, then onto a frame boundary. Only the pieces whose limits changed are written again: the
// others keep their files (renamed when their number changed), and the preview and pieces.json are made again. See spec music-videoclip, "A piece cut
// by hand".

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"veritmo/internal/music/videoclip"
)

// What can be done to the cuts (EditOp.Op).
const (
	// OpMove moves the cut that starts piece Piece (the second or any later one) to At.
	OpMove = "move"
	// OpSplit cuts piece Piece in two at At, a time inside it.
	OpSplit = "split"
	// OpJoin joins piece Piece with the one after it.
	OpJoin = "join"
	// OpDeleteCut deletes the cut that starts piece Piece (the second or any later one): the same as joining it with the one before.
	OpDeleteCut = "delete_cut"
)

// SnapWindow is how near, in seconds, a word start or a beat must be to the time the user gave for the cut to go to it.
const SnapWindow = 0.5

// EditOp is one change to the cuts of a chopped song.
type EditOp struct {
	Op string `json:"op"`
	// Piece is the number of the piece (from 1) the operation is about.
	Piece int `json:"piece"`
	// At is the time in seconds of the new cut (move and split).
	At float64 `json:"at"`
	// NoSnap puts the cut exactly where At says (still on a frame boundary) instead of at the nearest word start or beat.
	NoSnap bool `json:"no_snap"`
}

// Edit applies one change to the chop in o.Dir and gives back its manifest and the files it wrote (the pieces it touched, the preview and pieces.json).
// o.Audio is the song the chop was made from; o.Timing, when given, adds its beats and words to the places a cut snaps to.
func Edit(ctx context.Context, o Options, op EditOp) (Manifest, []string, error) {
	old, err := ReadManifest(o.Dir)
	if err != nil {
		return Manifest{}, nil, err
	}
	// the chop keeps its own size, frame rate and audio
	o.Size, o.FPS = old.Size, old.FPS
	o.AudioCodec = "aac"
	if old.AudioCodec == "pcm_s16le" {
		o.AudioCodec = "pcm"
	}
	if err := o.normalise(); err != nil {
		return Manifest{}, nil, err
	}
	pcm, err := Decode(ctx, o.Run, o.Audio)
	if err != nil {
		return Manifest{}, nil, err
	}
	if s := old.Cut.Silence; s != nil && s.Trimmed && pcm.Samples() == s.SongSamples && s.TailFromSample == old.Samples {
		pcm.Data = pcm.Data[:old.Samples*pcm.Frame()] // the silent tail was left out of the pieces: the song the pieces cover is the one without it
	}
	if pcm.Samples() != old.Samples || pcm.Rate != old.Rate || pcm.Channels != old.Channels {
		return Manifest{}, nil, fmt.Errorf("chop: this is not the song the pieces were cut from (%d samples, the pieces say %d)", pcm.Samples(), old.Samples)
	}

	bounds := []int{0}
	for _, p := range old.Pieces {
		bounds = append(bounds, p.ToSample)
	}
	var words []videoclip.Word
	checked := false
	for _, p := range old.Pieces {
		words = append(words, p.Words...)
		for _, l := range p.Lines {
			checked = checked || l.Heard != ""
		}
	}
	var starts []float64 // where a cut snaps to: the starts of the words and the beats
	for _, w := range words {
		starts = append(starts, w.Start)
	}
	if o.Timing != nil {
		for _, w := range o.Timing.Words {
			starts = append(starts, w.Start)
		}
		starts = append(starts, o.Timing.Beats...)
	}
	sort.Float64s(starts)

	n := op.Piece
	if n < 1 || n > len(old.Pieces) {
		return Manifest{}, nil, fmt.Errorf("chop: there is no piece %d (the song has %d)", n, len(old.Pieces))
	}
	var newBounds []int
	handAt, snapped := -1, false
	switch op.Op {
	case OpJoin:
		if n == len(old.Pieces) {
			return Manifest{}, nil, fmt.Errorf("chop: piece %d is the last one: there is nothing after it to join", n)
		}
		newBounds = removeAt(bounds, n)
	case OpDeleteCut:
		if n == 1 {
			return Manifest{}, nil, fmt.Errorf("chop: piece 1 starts the song: there is no cut to delete before it")
		}
		newBounds = removeAt(bounds, n-1)
	case OpSplit, OpMove:
		if math.IsNaN(op.At) || op.At <= 0 || op.At >= old.Seconds {
			return Manifest{}, nil, fmt.Errorf("chop: the cut must be inside the song (0 to %.3f seconds)", old.Seconds)
		}
		lo, hi := bounds[n-1], bounds[n] // the limits the new cut must stay between
		if op.Op == OpMove {
			if n == 1 {
				return Manifest{}, nil, fmt.Errorf("chop: piece 1 starts the song: its start cannot be moved")
			}
			lo, hi = bounds[n-2], bounds[n]
		}
		at, wasSnapped := op.At, false
		if !op.NoSnap {
			at, wasSnapped = snapTo(starts, op.At, SnapWindow)
		}
		if secLo, secHi := float64(lo)/float64(pcm.Rate), float64(hi)/float64(pcm.Rate); at <= secLo || at >= secHi {
			return Manifest{}, nil, fmt.Errorf("chop: a cut at %.3f s is not inside the part of the song it can go in (%.3f to %.3f s)", at, secLo, secHi)
		}
		cut := FrameGrid([]int{lo, int(math.Round(at * float64(pcm.Rate))), hi}, pcm.Rate, o.FPS, sampleTimes(starts, pcm.Rate))
		if len(cut) != 3 {
			return Manifest{}, nil, fmt.Errorf("chop: a cut at %.3f s would leave a piece shorter than one frame", at)
		}
		handAt, snapped = cut[1], wasSnapped
		if op.Op == OpSplit {
			newBounds = insertAt(bounds, n, handAt)
		} else {
			newBounds = append([]int{}, bounds...)
			newBounds[n-1] = handAt
		}
	default:
		return Manifest{}, nil, fmt.Errorf("chop: the change %q must be move, split, join or delete_cut", op.Op)
	}

	// the pieces of the new cuts: those with the same limits as before keep their files
	m := newManifest(o, pcm, old.Cut)
	m.Cut.Edited = true
	m.Pieces = nil
	reuse := map[int]Piece{} // new piece index -> the old one with the same limits
	for i := 0; i+1 < len(newBounds); i++ {
		for _, p := range old.Pieces {
			if p.FromSample == newBounds[i] && p.ToSample == newBounds[i+1] {
				reuse[i] = p
			}
		}
	}
	var made []Piece
	for i := 0; i+1 < len(newBounds); i++ {
		from, to := newBounds[i], newBounds[i+1]
		p := m.newPiece(i+1, len(newBounds)-1, from, to, pcm, o)
		if prev, ok := reuse[i]; ok {
			p.Section, p.Cut, p.Snapped, p.Words, p.Lines, p.Doubtful, p.Outro = prev.Section, prev.Cut, prev.Snapped, prev.Words, prev.Lines, prev.Doubtful, prev.Outro
		} else {
			if base := pieceAt(old.Pieces, from); base != nil {
				p.Section, p.Cut, p.Snapped, p.Outro = base.Section, base.Cut, base.Snapped, base.Outro
			}
			if from == handAt {
				p.Cut, p.Snapped = CutHand, snapped
			}
			p.Words = wordsFrom(words, p.Start, p.End, to == pcm.Samples())
			p.Lines = linesOf(p.Words, checked)
			p.Doubtful = anyDoubt(p.Words)
		}
		made = append(made, p)
	}
	m.Pieces = made
	m.Cut.Kinds, m.Cut.Snapped = map[string]int{}, 0
	for i, p := range made {
		if i > 0 {
			m.Cut.Kinds[p.Cut]++
			if p.Snapped {
				m.Cut.Snapped++
			}
		}
	}

	// move the files that stay, delete the ones that go, write the new ones
	if err := renameKept(o, old.Pieces, made, reuse); err != nil {
		return Manifest{}, nil, err
	}
	var wrote []string
	for i, p := range made {
		if _, ok := reuse[i]; ok {
			continue
		}
		if err := writePiece(ctx, o, pcm, p); err != nil {
			return Manifest{}, nil, err
		}
		wrote = append(wrote, p.File, p.Audio)
	}
	m, err = finish(ctx, o, pcm, m)
	wrote = append(wrote, PreviewFile, ManifestFile)
	return m, wrote, err
}

// ReadManifest reads the pieces.json of a chop.
func ReadManifest(dir string) (Manifest, error) {
	raw, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return Manifest{}, fmt.Errorf("chop: there are no pieces to change here (%v): chop the song first", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Pieces) == 0 {
		return Manifest{}, fmt.Errorf("chop: pieces.json is not a list of pieces")
	}
	return m, nil
}

// HandCuts are the times (seconds) of the cuts the user made by hand in the chop of dir; none when there is no chop or none was edited.
func HandCuts(dir string) []float64 {
	m, err := ReadManifest(dir)
	if err != nil {
		return nil
	}
	var out []float64
	for _, p := range m.Pieces {
		if p.Cut == CutHand {
			out = append(out, p.Start)
		}
	}
	return out
}

func removeAt(b []int, i int) []int {
	out := append([]int{}, b[:i]...)
	return append(out, b[i+1:]...)
}

func insertAt(b []int, i, v int) []int {
	out := append([]int{}, b[:i]...)
	out = append(out, v)
	return append(out, b[i:]...)
}

// snapTo is the time of the sorted list nearest to t within window seconds, and whether there was one.
func snapTo(times []float64, t, window float64) (float64, bool) {
	if i := nearestIdx(times, t); i >= 0 && math.Abs(times[i]-t) <= window {
		return times[i], true
	}
	return t, false
}

func nearestIdx(times []float64, t float64) int {
	if len(times) == 0 {
		return -1
	}
	i := sort.SearchFloat64s(times, t)
	if i == len(times) || (i > 0 && t-times[i-1] <= times[i]-t) {
		i--
	}
	return i
}

func sampleTimes(times []float64, rate int) []int {
	out := make([]int, len(times))
	for i, t := range times {
		out[i] = int(math.Round(t * float64(rate)))
	}
	return out
}

// pieceAt is the piece that holds the sample, nil when none does.
func pieceAt(pieces []Piece, sample int) *Piece {
	for i := range pieces {
		if sample >= pieces[i].FromSample && sample < pieces[i].ToSample {
			return &pieces[i]
		}
	}
	return nil
}

// wordsFrom are the words of the song (in order) that start in [from, to) seconds; the last piece takes the rest.
func wordsFrom(words []videoclip.Word, from, to float64, last bool) []videoclip.Word {
	out := []videoclip.Word{}
	for _, w := range words {
		if w.Start >= from-1e-6 && (w.Start < to-1e-6 || last) {
			out = append(out, w)
		}
	}
	return out
}

// renameKept gives the pieces that keep their limits the names of their new numbers, deletes the files of the pieces that go and leaves the room for
// the new ones. Two steps through a temporary name, so that piece 6 becoming piece 7 does not write over the old 7.
func renameKept(o Options, old, made []Piece, reuse map[int]Piece) error {
	type move struct{ from, to string }
	var pending []move
	stay := map[string]bool{}
	for i, p := range made {
		prev, ok := reuse[i]
		if !ok {
			continue
		}
		if prev.File == p.File && prev.Audio == p.Audio {
			stay[prev.File], stay[prev.Audio] = true, true
			continue
		}
		for _, f := range [][2]string{{prev.File, p.File}, {prev.Audio, p.Audio}} {
			tmp := ".mv-" + strconv.Itoa(i) + "-" + f[1]
			if err := os.Rename(filepath.Join(o.Dir, f[0]), filepath.Join(o.Dir, tmp)); err != nil {
				return fmt.Errorf("chop: %w", err)
			}
			pending = append(pending, move{tmp, f[1]})
		}
	}
	for _, p := range old { // the files of the pieces that were not kept
		for _, f := range []string{p.File, p.Audio} {
			if stay[f] {
				continue
			}
			if err := os.Remove(filepath.Join(o.Dir, f)); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("chop: %w", err)
			}
		}
	}
	for _, mv := range pending {
		if err := os.Rename(filepath.Join(o.Dir, mv.from), filepath.Join(o.Dir, mv.to)); err != nil {
			return fmt.Errorf("chop: %w", err)
		}
	}
	return nil
}
