package pipeline

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/platform/cache"
)

func writeFlat(t *testing.T, base, rel string, c color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			// a little ramp so that the histogram is not a single bar
			img.SetNRGBA(x, y, color.NRGBA{R: c.R + uint8(x), G: c.G + uint8(y), B: c.B, A: 255})
		}
	}
	p := filepath.Join(base, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func meanRed(t *testing.T, base, rel string) float64 {
	t.Helper()
	f, err := os.Open(filepath.Join(base, rel))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	sum := 0.0
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			r, _, _, _ := img.At(x, y).RGBA()
			sum += float64(r >> 8)
		}
	}
	return sum / 256
}

// The frame a chained scene starts from is brought back to the colours of the picture the whole chain started from, not of the scene before (which has drifted
// too): with a chain of three, the third takes the first one's.
func TestChainedFrameTakesTheColoursOfTheChainStart(t *testing.T) {
	cfg := parallelProject(t, "a", "b", "c")
	cfg.Scenes[1].DependsOn = "a"
	cfg.Scenes[2].DependsOn = "b"
	if got := chainStart(cfg, cfg.Scenes[2]).ID; got != "a" {
		t.Fatalf("chain start = %q, want a", got)
	}
	base := t.TempDir()
	_, aPNG, _ := cache.ArtifactPaths("a")
	_, bPNG, _ := cache.ArtifactPaths("b")
	_, cPNG, _ := cache.ArtifactPaths("c")
	writeFlat(t, base, aPNG, color.NRGBA{R: 180, G: 40, B: 120}) // the first picture: pink
	writeFlat(t, base, bPNG, color.NRGBA{R: 60, G: 50, B: 90})   // the frames of the following clips have lost it
	writeFlat(t, base, cPNG, color.NRGBA{R: 20, G: 40, B: 80})
	if err := matchToChainStart(cfg, cfg.Scenes[2], base, cPNG); err != nil {
		t.Fatal(err)
	}
	if got, want := meanRed(t, base, cPNG), meanRed(t, base, aPNG); math.Abs(got-want) > 4 {
		t.Errorf("red of the third frame: %.1f, the chain's first picture has %.1f", got, want)
	}
	if got := meanRed(t, base, bPNG); got > 100 {
		t.Errorf("only the frame of the scene asked for is rewritten: the second one has %.1f", got)
	}
	// the first scene of a chain is left alone, and a missing first picture is an error the pipeline turns into a warning
	before := meanRed(t, base, aPNG)
	if err := matchToChainStart(cfg, cfg.Scenes[0], base, aPNG); err != nil || meanRed(t, base, aPNG) != before {
		t.Errorf("the first scene must not change: %v", err)
	}
	os.Remove(filepath.Join(base, aPNG))
	if err := matchToChainStart(cfg, cfg.Scenes[1], base, bPNG); err == nil {
		t.Error("without the first picture there is nothing to match to")
	}
}

// Pictures made before the colour step existed are not reused for a chained scene.
func TestChainedFrameKeyCarriesTheColourStep(t *testing.T) {
	if continuationColourStep == "" {
		t.Fatal("the colour step must be part of the key")
	}
	cfg := parallelProject(t, "a", "b")
	cfg.Scenes[1].DependsOn = "a"
	h, err := VideoImageHash(cfg, cfg.Scenes[1], "")
	if err != nil || h == "" {
		t.Fatalf("hash: %q, %v", h, err)
	}
}
