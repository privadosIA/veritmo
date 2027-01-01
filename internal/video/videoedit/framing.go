package videoedit

// framing.go: the control of motion control is given the size and the cut of the person of the picture. sd cuts the picture to the shape of the clip
// from its centre and the model keeps that framing: a control framed otherwise is thrown away (seen in the trial try-character-animation with a picture
// cut at the hips and a control of the whole body).

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"

	"veritmo/internal/video/depthfigure"
)

// FramingAuto is the `framing` setting that reads the cut from the picture, and BodyAuto the `body` setting that measures the person of it.
const (
	FramingAuto = "auto"
	BodyAuto    = "auto"
)

// The widths of shoulders, against the height, that a person facing the camera with the arms down can have: outside them something else was measured
// (arms spread, a person seen from the side or covered).
const leastShoulders, mostShoulders = 0.17, 0.42

// standardFrame is where a person is taken to be when the picture cannot be looked at: in the middle, with a little air over the head.
func standardFrame(cut string, w, h int) depthfigure.Frame {
	f := depthfigure.Frame{Cut: cut, MiddleOfX: float64(w) / 2, Low: float64(h)}
	switch cut {
	case depthfigure.Half:
		f.Top = .09 * float64(h)
	case depthfigure.Knees:
		f.Top = .07 * float64(h)
	default:
		f.Cut, f.Top, f.Low = depthfigure.Full, .06*float64(h), .95*float64(h)
	}
	return f
}

// silhouette is what a grey or black and white picture shows above a level: its box, and the middle of its top part (the head).
type silhouette struct {
	left, top, right, bottom int
	head                     float64
}

func (s silhouette) height() float64 { return float64(s.bottom - s.top) }
func (s silhouette) middle() float64 { return float64(s.left+s.right) / 2 }

// silhouetteOf finds the pixels brighter than level; ok is false when there are next to none.
func silhouetteOf(img image.Image, level uint32) (silhouette, bool) {
	b := img.Bounds()
	s := silhouette{left: b.Dx(), top: b.Dy()}
	lit := func(x, y int) bool {
		r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
		return (r+g+bl)/3 > level*257
	}
	n := 0
	for y := range b.Dy() {
		for x := range b.Dx() {
			if lit(x, y) {
				s.left, s.right = min(s.left, x), max(s.right, x+1)
				s.top, s.bottom = min(s.top, y), max(s.bottom, y+1)
				n++
			}
		}
	}
	if n < b.Dx()*b.Dy()/500 {
		return silhouette{}, false
	}
	sum, count := 0.0, 0
	for y := s.top; y < s.top+max(int(s.height()*.12), 1); y++ {
		for x := s.left; x < s.right; x++ {
			if lit(x, y) {
				sum, count = sum+float64(x)+.5, count+1
			}
		}
	}
	s.head = s.middle()
	if count > 0 {
		s.head = sum / float64(count)
	}
	return s, true
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

// frameFromMask places the person the mask of the picture shows. cut is what is shown of the person, "" when nothing said it: then a person that ends
// above the bottom edge is a whole body, and one that reaches it is taken to be cut at the knees.
func frameFromMask(s silhouette, cut string, people, h int) depthfigure.Frame {
	if cut == "" {
		cut = depthfigure.Knees
		if float64(s.bottom) < .97*float64(h) {
			cut = depthfigure.Full
		}
	}
	f := depthfigure.Frame{Cut: cut, Top: float64(s.top), Low: float64(s.bottom), MiddleOfX: s.head}
	if people > 1 {
		f.MiddleOfX = s.middle()
	}
	// what is cut is cut by the edge of the picture; a mask that stops a little short of it lost the last of the legs
	if cut != depthfigure.Full && f.Low >= .9*float64(h) {
		f.Low = float64(h)
	}
	return f
}

// buildOf is the build nearest to the person the mask shows, placed as f says; "" when the shoulders cannot be measured.
func buildOf(img image.Image, s silhouette, f depthfigure.Frame, people int) depthfigure.Build {
	if people > 1 {
		return ""
	}
	b := img.Bounds()
	lit := func(x, y int) bool {
		r, _, _, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
		return r > 127*257
	}
	width := depthfigure.ShoulderWidth(lit, b.Dx(), b.Dy(), f.Top, (f.Low-f.Top)/ofFullHeight[f.Cut], s.head)
	if width < leastShoulders || width > mostShoulders {
		return ""
	}
	return depthfigure.BuildFor(width)
}

// personFrame asks the person mask of the vision service where the person of the picture is, in the w×h of the clip. ok is false without the service
// or when it finds nobody.
func (c *Catalog) personFrame(ctx context.Context, picture, cut string, w, h int, work string) (depthfigure.Frame, bool, error) {
	v := c.VisionOf()
	if v == nil {
		return depthfigure.Frame{}, false, nil
	}
	if ok, _ := v.Ready(ctx); !ok {
		return depthfigure.Frame{}, false, nil
	}
	frames, masks := filepath.Join(work, "picture"), filepath.Join(work, "picture-mask")
	for _, d := range []string{frames, masks} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return depthfigure.Frame{}, false, err
		}
	}
	// as sd does with the picture: cut to the shape from the centre, then scaled
	filter := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,format=rgb24", w, h, w, h)
	if err := runFFmpeg(ctx, []string{"-hide_banner", "-loglevel", "error", "-y", "-i", picture, "-vf", filter, "-frames:v", "1", filepath.Join(frames, "0001.png")}); err != nil {
		return depthfigure.Frame{}, false, err
	}
	sum, err := v.Mask(ctx, frames, masks)
	if err != nil {
		return depthfigure.Frame{}, false, fmt.Errorf("the person of the picture could not be found: %w", err)
	}
	img, err := readPNG(filepath.Join(masks, "0001.png"))
	if err != nil {
		return depthfigure.Frame{}, false, nil
	}
	s, ok := silhouetteOf(img, 127)
	if !ok {
		return depthfigure.Frame{}, false, nil
	}
	people := 1
	if len(sum.Masks) > 0 {
		people = sum.Masks[0].People
	}
	f := frameFromMask(s, cut, people, h)
	f.Build = buildOf(img, s, f, people)
	return f, true, nil
}

// ofFullHeight is the part of a whole body, from the top of the head down, that each cut shows.
var ofFullHeight = map[string]float64{depthfigure.Full: 1, depthfigure.Knees: .73, depthfigure.Half: .50}

// reframeControl moves and scales the control taken from a video, the same for every picture, so that its people in the first one have the size and
// the cut of the frame. It gives how many of the pictures can be used (one of the lengths, longest first) before the people leave the picture or fall
// below half the size they had, and why it is fewer than all. The control is written again in place; a control with nothing in its first picture is
// left as it is.
func reframeControl(dir string, f depthfigure.Frame, w, h int, lengths []int) (used int, why string, err error) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	sort.Strings(files)
	if len(files) < lengths[0] {
		return 0, "", fmt.Errorf("the control has %d frames, not %d", len(files), lengths[0])
	}
	first, err := readPNG(files[0])
	if err != nil {
		return 0, "", err
	}
	from, ok := silhouetteOf(first, 8)
	if !ok {
		return lengths[0], "", nil
	}
	tall := from.height()
	if from.bottom < first.Bounds().Dy()-2 { // a whole body in the source: only the part the picture shows is matched
		tall *= ofFullHeight[f.Cut]
	}
	if tall < 1 {
		return lengths[0], "", nil
	}
	s := (f.Low - f.Top) / tall
	tx, ty := f.MiddleOfX-s*from.head, f.Top-s*float64(from.top)

	used = lengths[0]
	for k := 1; k < lengths[0]; k++ {
		img, err := readPNG(files[k])
		if err != nil {
			return 0, "", err
		}
		b, ok := silhouetteOf(img, 8)
		if !ok {
			continue
		}
		middle := tx + s*b.middle()
		if b.height() < .5*from.height() {
			why = whyFar
		} else if middle < .05*float64(w) || middle > .95*float64(w) {
			why = whyOut
		} else {
			continue
		}
		used = lengths[len(lengths)-1]
		for _, n := range lengths {
			if n <= k {
				used = n
				break
			}
		}
		if used == lengths[0] {
			why = "" // it happens after the clip can be made shorter
		}
		break
	}
	for k := range used {
		img, err := readPNG(files[k])
		if err != nil {
			return 0, "", err
		}
		out := moved(img, s, tx, ty, w, h)
		file, err := os.Create(files[k])
		if err != nil {
			return 0, "", err
		}
		if err := png.Encode(file, out); err != nil {
			file.Close()
			return 0, "", err
		}
		if err := file.Close(); err != nil {
			return 0, "", err
		}
	}
	for _, left := range files[used:] {
		if err := os.Remove(left); err != nil {
			return 0, "", err
		}
	}
	return used, why, nil
}

// moved is the grey picture scaled by s and put at tx, ty on a black w×h picture of three channels.
func moved(img image.Image, s, tx, ty float64, w, h int) *image.RGBA {
	b := img.Bounds()
	grey := make([]float64, b.Dx()*b.Dy())
	for y := range b.Dy() {
		for x := range b.Dx() {
			r, _, _, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			grey[y*b.Dx()+x] = float64(r >> 8)
		}
	}
	at := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= b.Dx() || y >= b.Dy() {
			return 0
		}
		return grey[y*b.Dx()+x]
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sy := (float64(y)+.5-ty)/s - .5
		y0 := int(math.Floor(sy))
		fy := sy - float64(y0)
		for x := range w {
			sx := (float64(x)+.5-tx)/s - .5
			x0 := int(math.Floor(sx))
			fx := sx - float64(x0)
			v := (at(x0, y0)*(1-fx)+at(x0+1, y0)*fx)*(1-fy) + (at(x0, y0+1)*(1-fx)+at(x0+1, y0+1)*fx)*fy
			g := uint8(math.Round(v))
			i := (y*w + x) * 4
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = g, g, g, 255
		}
	}
	return out
}

// The two reasons reframeControl gives, and the word a screen reads for each.
const (
	whyFar = "the people of the video go too far away"
	whyOut = "the people of the video walk out of the picture"
)

func causeOf(why string) string {
	if why == whyFar {
		return "too_far"
	}
	return "out_of_picture"
}
