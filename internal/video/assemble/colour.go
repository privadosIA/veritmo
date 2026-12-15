package assemble

// colour.go: the colour of a picture brought to that of another, one channel at a time (histogram matching). A clip that goes on from the last frame of the
// one before starts from a picture whose colours have drifted a little more at each clip (measured: the pink and silver of a jacket gone in 4-5 clips);
// bringing the frame back to the colours of the picture the chain started from keeps the drift from piling up. It is a pure Go step on PNG files: no
// program, no model.

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // the reference may be a jpeg
	"image/png"
	"os"
)

// MatchColour rewrites the picture at path so that each of its red, green and blue histograms follows that of the picture at referencePath. The shape of
// the picture is not touched, only the value each channel gives to its pixels.
func MatchColour(path, referencePath string) error {
	src, err := readImage(path)
	if err != nil {
		return err
	}
	ref, err := readImage(referencePath)
	if err != nil {
		return err
	}
	out := MatchChannels(src, ref)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, out); err != nil {
		f.Close()
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return f.Close()
}

func readImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return img, nil
}

// MatchChannels returns src with the histogram of every colour channel matched to ref's: a value v of a channel becomes the value of ref's channel that
// has the same share of pixels at or below it as v has in src.
func MatchChannels(src, ref image.Image) *image.NRGBA {
	var lut [3][256]uint8
	for c := 0; c < 3; c++ {
		lut[c] = matchTable(channelCDF(src, c), channelCDF(ref, c))
	}
	b := src.Bounds()
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := src.At(x, y).RGBA()
			// RGBA is premultiplied; a picture here is opaque, and a translucent pixel keeps its alpha
			out.SetNRGBA(x, y, color.NRGBA{R: lut[0][r>>8], G: lut[1][g>>8], B: lut[2][bl>>8], A: uint8(a >> 8)})
		}
	}
	return out
}

// channelCDF is the cumulative share of pixels at or below each value of one channel (0 red, 1 green, 2 blue).
func channelCDF(img image.Image, ch int) [256]float64 {
	var hist [256]float64
	b := img.Bounds()
	n := 0.0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			v := [3]uint32{r, g, bl}[ch] >> 8
			hist[v]++
			n++
		}
	}
	var cdf [256]float64
	sum := 0.0
	for i, h := range hist {
		sum += h
		if n > 0 {
			cdf[i] = sum / n
		}
	}
	return cdf
}

// matchTable maps each value of the source to the smallest value of the reference whose cumulative share reaches the source's.
func matchTable(src, ref [256]float64) [256]uint8 {
	var t [256]uint8
	j := 0
	for v := 0; v < 256; v++ {
		for j < 255 && ref[j] < src[v] {
			j++
		}
		t[v] = uint8(j)
	}
	return t
}
