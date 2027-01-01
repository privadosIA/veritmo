package videoedit

// motionjoin.go: a clip longer than what the card makes in one run of the model is made in pieces that share joinPictures pictures. The shared ones of
// the piece before are put at the start of the control of the next, the colour of the next is matched to them and the two are cross-faded over them,
// which is what takes the jump away (trial try-character-animation, "Two windows without a jump").

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
)

const (
	// joinPictures are the pictures two pieces share.
	joinPictures = 9
	// mostPieces is how many pieces a clip is made in at most: each is drawn from the last picture of the one before, so the colour and then the face
	// move away from the picture piece after piece. Measured with 13 pieces (try-character-animation): the first four are the picture's person, from the
	// fifth the colour burns.
	mostPieces = 4
)

// PiecesOf are the pictures of each run of the model for a clip of total pictures on a card that makes at most window in one: as few pieces as can be,
// all of the same length (4n+1, at least that of the shortest clip). They may add up to a few pictures more than total; those are dropped.
func PiecesOf(total, window int) []int {
	if total <= window {
		return []int{total}
	}
	k := 1 + int(math.Ceil(float64(total-window)/float64(window-joinPictures)))
	n := int(math.Ceil(float64(total+(k-1)*joinPictures) / float64(k)))
	n = max((n-1+3)/4*4+1, FramesFor(MinMotionSeconds))
	out := make([]int, k)
	for i := range out {
		out[i] = min(n, window)
	}
	return out
}

// MotionPieces are the pieces of a clip of that many seconds on a card of totalMB.
func MotionPieces(totalMB, seconds int) []int {
	_, window := MotionModelFor(totalMB)
	if window == 0 {
		return nil
	}
	return PiecesOf(FramesFor(seconds), FramesFor(window))
}

// PieceSeconds is the length, in whole seconds, of the longest piece: what the memory of the card is asked for.
func PieceSeconds(pieces []int) int {
	most := 0
	for _, n := range pieces {
		most = max(most, n)
	}
	return max((most-1+MotionFPS-1)/MotionFPS, MinMotionSeconds)
}

// MotionLimit is the longest clip a card of totalMB makes, joining pieces; 0 when it makes none. The small model is not joined.
func MotionLimit(totalMB int) int {
	engine, window := MotionModelFor(totalMB)
	if engine != EngineVace14B {
		return window
	}
	most := window
	for s := window + 1; s <= MaxMotionSeconds && len(PiecesOf(FramesFor(s), FramesFor(window))) <= mostPieces; s++ {
		most = s
	}
	return most
}

// sharedPictures are the pictures of the clip each join of pieces is made over: the first and the one after the last of each.
func sharedPictures(pieces []int) [][2]int {
	var out [][2]int
	done := 0
	for p, n := range pieces {
		from := max(done-joinPictures, 0)
		if p > 0 {
			out = append(out, [2]int{from, done})
		}
		done = from + n
	}
	return out
}

// pieceRun makes one run of the model: pictures of control with reference as the picture, written to out. It gives the video that was written.
type pieceRun func(control, reference string, pictures int, out string) (string, error)

// joinedClip makes a clip of total pictures in the given pieces and leaves them, joined, in the folder it gives as %04d.png.
func joinedClip(ctx context.Context, control, picture string, total int, pieces []int, work string, run pieceRun) (string, error) {
	controls, _ := filepath.Glob(filepath.Join(control, "*.png"))
	sort.Strings(controls)
	if len(controls) == 0 {
		return "", fmt.Errorf("the control is empty")
	}
	final := filepath.Join(work, "joined")
	if err := os.MkdirAll(final, 0o755); err != nil {
		return "", err
	}
	name := func(dir string, i int) string { return filepath.Join(dir, fmt.Sprintf("%04d.png", i+1)) }
	done := 0 // the pictures of the clip made so far
	for p, n := range pieces {
		from := max(done-joinPictures, 0)
		dir := filepath.Join(work, fmt.Sprintf("piece-%d", p+1))
		in, out := filepath.Join(dir, "control"), filepath.Join(dir, "out")
		for _, d := range []string{in, out} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				return "", err
			}
		}
		for i := range n {
			src := controls[min(from+i, len(controls)-1)] // the last pose is held past the end
			if p > 0 && i < joinPictures {
				src = name(final, from+i)
			}
			if err := copyFile(src, name(in, i)); err != nil {
				return "", err
			}
		}
		reference := picture
		if p > 0 {
			reference = name(in, joinPictures-1)
		}
		video, err := run(in, reference, n, filepath.Join(dir, "piece.mp4"))
		if err != nil {
			return "", fmt.Errorf("piece %d of %d: %w", p+1, len(pieces), err)
		}
		if err := runFFmpeg(ctx, []string{"-hide_banner", "-loglevel", "error", "-y", "-i", video, "-pix_fmt", "rgb24", "-fps_mode", "passthrough", filepath.Join(out, "%04d.png")}); err != nil {
			return "", err
		}
		made := make([]*image.RGBA, n)
		for i := range made {
			if made[i], err = readRGBA(name(out, i)); err != nil {
				return "", fmt.Errorf("piece %d of %d has fewer than %d pictures: %w", p+1, len(pieces), n, err)
			}
		}
		if p > 0 {
			shared := make([]*image.RGBA, joinPictures)
			for i := range shared {
				if shared[i], err = readRGBA(name(final, from+i)); err != nil {
					return "", err
				}
			}
			matchColour(shared, made)
			for i := range shared {
				crossFade(made[i], shared[i], float64(i+1)/float64(joinPictures+1))
			}
		}
		for i, img := range made {
			if from+i >= total {
				break
			}
			if err := savePNG(name(final, from+i), img); err != nil {
				return "", err
			}
		}
		done = from + n
	}
	if done < total {
		return "", fmt.Errorf("the pieces make %d pictures, not %d", done, total)
	}
	return final, nil
}

// matchColour moves each channel of next so that its first pictures have the mean and the contrast of shared, those of the piece before.
func matchColour(shared, next []*image.RGBA) {
	stats := func(pictures []*image.RGBA, c int) (mean, spread float64) {
		var sum, squares, n float64
		for _, img := range pictures {
			for i := c; i < len(img.Pix); i += 4 {
				v := float64(img.Pix[i])
				sum, squares, n = sum+v, squares+v*v, n+1
			}
		}
		mean = sum / n
		return mean, math.Sqrt(max(squares/n-mean*mean, 0))
	}
	for c := range 3 {
		want, wide := stats(shared, c)
		has, narrow := stats(next[:len(shared)], c)
		gain := 1.0
		if narrow > 1 {
			gain = wide / narrow
		}
		var to [256]uint8
		for v := range to {
			to[v] = uint8(math.Round(max(0, min(255, (float64(v)-has)*gain+want))))
		}
		for _, img := range next {
			for i := c; i < len(img.Pix); i += 4 {
				img.Pix[i] = to[img.Pix[i]]
			}
		}
	}
}

// crossFade leaves in next the mix of before and next, u of the way to next.
func crossFade(next, before *image.RGBA, u float64) {
	for i := range next.Pix {
		next.Pix[i] = uint8(math.Round(float64(before.Pix[i])*(1-u) + float64(next.Pix[i])*u))
	}
}

func readRGBA(path string) (*image.RGBA, error) {
	img, err := readPNG(path)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out, nil
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}
