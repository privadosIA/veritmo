package assemble

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// gradient is a picture whose channels run from lo to hi across its width: red and green rise, blue falls.
func gradient(w, h int, lo, hi [3]uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			t := float64(x) / float64(w-1)
			at := func(c int) uint8 { return uint8(math.Round(float64(lo[c]) + t*float64(int(hi[c])-int(lo[c])))) }
			img.SetNRGBA(x, y, color.NRGBA{R: at(0), G: at(1), B: at(2), A: 255})
		}
	}
	return img
}

func meanOf(img image.Image, ch int) float64 {
	b := img.Bounds()
	sum, n := 0.0, 0.0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			sum += float64([3]uint32{r, g, bl}[ch] >> 8)
			n++
		}
	}
	return sum / n
}

// A dark, blue-ish picture brought to the colours of a bright, pink one takes its channel means to the reference's, and a picture matched to itself does not change.
func TestMatchChannelsBringsTheMeansToTheReference(t *testing.T) {
	src := gradient(64, 8, [3]uint8{0, 0, 20}, [3]uint8{60, 40, 120}) // dark and blue
	ref := gradient(48, 6, [3]uint8{100, 0, 60}, [3]uint8{255, 120, 200})
	out := MatchChannels(src, ref)
	for c := 0; c < 3; c++ {
		if d := math.Abs(meanOf(out, c) - meanOf(ref, c)); d > 4 {
			t.Errorf("channel %d: mean %.1f, reference %.1f", c, meanOf(out, c), meanOf(ref, c))
		}
		if math.Abs(meanOf(src, c)-meanOf(ref, c)) < 20 {
			t.Fatalf("the test pictures must differ in channel %d", c)
		}
	}
	same := MatchChannels(src, src)
	for c := 0; c < 3; c++ {
		if d := math.Abs(meanOf(same, c) - meanOf(src, c)); d > 1.5 {
			t.Errorf("channel %d changed by %.1f when matched to itself", c, d)
		}
	}
	if out.Bounds() != src.Bounds() {
		t.Error("the shape of the picture must not change")
	}
}

// The order of the values is kept (a brighter pixel stays at least as bright), so the shapes in the picture are still there.
func TestMatchChannelsKeepsTheOrderOfTheValues(t *testing.T) {
	src := gradient(64, 1, [3]uint8{0, 10, 20}, [3]uint8{200, 150, 100})
	ref := gradient(64, 1, [3]uint8{80, 80, 80}, [3]uint8{120, 255, 90})
	out := MatchChannels(src, ref)
	for x := 1; x < 64; x++ {
		a, b := out.NRGBAAt(x-1, 0), out.NRGBAAt(x, 0)
		if b.R < a.R || b.G < a.G || b.B < a.B {
			t.Fatalf("pixel %d is darker than the one before: %v < %v", x, b, a)
		}
	}
}

func TestMatchColourRewritesTheFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, img image.Image) string {
		p := filepath.Join(dir, name)
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
		return p
	}
	srcPath := write("frame.png", gradient(32, 4, [3]uint8{0, 0, 0}, [3]uint8{50, 50, 90}))
	refPath := write("start.png", gradient(32, 4, [3]uint8{120, 20, 60}, [3]uint8{255, 140, 220}))
	if err := MatchColour(srcPath, refPath); err != nil {
		t.Fatal(err)
	}
	got, err := readImage(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := readImage(refPath)
	for c := 0; c < 3; c++ {
		if d := math.Abs(meanOf(got, c) - meanOf(ref, c)); d > 5 {
			t.Errorf("channel %d of the rewritten file: %.1f against %.1f", c, meanOf(got, c), meanOf(ref, c))
		}
	}
	if err := MatchColour(srcPath, filepath.Join(dir, "missing.png")); err == nil {
		t.Error("a missing reference is an error")
	}
}
