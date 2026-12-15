package assemble

import (
	"image"
	"image/color"
	"testing"
)

func fill(c color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// A picture of skin colour is measured as skin with its chroma, a grey one as no skin, and a more saturated skin has more chroma.
func TestMeasureLook_SkinIsFoundByItsColourAndItsChromaGrowsWithSaturation(t *testing.T) {
	pale := MeasureLook([]image.Image{fill(color.NRGBA{R: 205, G: 160, B: 135, A: 255})})
	vivid := MeasureLook([]image.Image{fill(color.NRGBA{R: 235, G: 140, B: 95, A: 255})})
	if pale.Skin < 0.99 || vivid.Skin < 0.99 {
		t.Fatalf("both are skin colours: %+v %+v", pale, vivid)
	}
	if !(vivid.SkinChroma > pale.SkinChroma+8 && vivid.Saturation > pale.Saturation) {
		t.Errorf("the more saturated skin has more chroma and saturation: %+v vs %+v", vivid, pale)
	}
	grey := MeasureLook([]image.Image{fill(color.NRGBA{R: 120, G: 120, B: 120, A: 255})})
	if grey.Skin != 0 || grey.SkinChroma != 0 || grey.Saturation != 0 {
		t.Errorf("grey is not skin and has no saturation: %+v", grey)
	}
	// a frame that is almost black has no saturation to speak of, whatever its hue
	dark := MeasureLook([]image.Image{fill(color.NRGBA{R: 20, G: 2, B: 2, A: 255})})
	if dark.Saturation != 0 {
		t.Errorf("a pixel under the dark value is left out of the mean: %+v", dark)
	}
	// a few skin pixels in a big frame are too few to say anything about skin
	img := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 30, G: 40, B: 90, A: 255})
		}
	}
	img.SetNRGBA(1, 1, color.NRGBA{R: 235, G: 140, B: 95, A: 255})
	if l := MeasureLook([]image.Image{img}); l.SkinChroma != 0 {
		t.Errorf("under MinSkinShare the skin chroma is not reported: %+v", l)
	}
}

func TestGradeFactor(t *testing.T) {
	ref := Look{Skin: 0.17, SkinChroma: 26}
	for _, c := range []struct {
		name string
		clip Look
		ref  Look
		tol  float64
		want float64
	}{
		{"no skin to judge", Look{Saturation: 0.9}, ref, 0, 1},
		{"skin like the reference's", Look{SkinChroma: 26}, ref, 0, 1},
		{"inside the tolerance", Look{SkinChroma: 29.9}, ref, 0, 1},
		{"a little over is not worth an encode", Look{SkinChroma: 30.2}, ref, 0, 1},
		{"over: brought to the limit", Look{SkinChroma: 40}, ref, 0, 0.747},
		{"a wider tolerance lets it be", Look{SkinChroma: 40}, ref, 1.6, 1},
		{"never lower than the floor", Look{SkinChroma: 120}, ref, 0, MinGradeFactor},
		{"a reference without skin: natural skin chroma", Look{SkinChroma: 40}, Look{Saturation: 0.2}, 0, 0.747},
	} {
		if got := GradeFactor(c.clip, c.ref, c.tol); got != c.want {
			t.Errorf("%s: factor %v, want %v", c.name, got, c.want)
		}
	}
}

func TestGradeArgs_ScaleTheSaturationAndKeepTheSound(t *testing.T) {
	args := GradeArgs("in.mp4", 0.74, "out.mp4")
	line := ""
	for _, a := range args {
		line += a + " "
	}
	for _, want := range []string{"-vf eq=saturation=0.740", "-c:a copy", "-map 0:a?", "-pix_fmt yuv420p", "out.mp4"} {
		if !contains(line, want) {
			t.Errorf("missing %q in %s", want, line)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
