package assemble

// saturation.go: the colour grade of a clip, measured and brought down. A generated clip can come out with the reds and the oranges pushed far past those of the
// picture it started from (a face lit red, skin that turns orange). What gives it away is the skin: measured on the faro videoclip, the chroma (CIELAB C*) of the
// skin of the clips people called oversaturated was 31-41 against 26 in the reference picture of the character, and 24-27 in the clips that looked right, while
// the mean saturation of the whole frame cannot tell them apart (a night scene is dark and every dark pixel is "saturated" in HSV). So the limit is the skin's:
// a clip whose skin is more colourful than the reference's times a tolerance gets one `eq=saturation` factor for the whole clip, so the cuts inside it stay as
// they were. It is pure Go on decoded frames (no model): the skin is found by its colour (the Cb/Cr box of skin tones), so it needs no face detector and also
// finds hands and necks. The mean HSV saturation of the frames is measured too, to be reported before and after.

import (
	"fmt"
	"image"
	"math"
)

// Look is how colourful a picture, or the frames of a clip, are.
type Look struct {
	// Saturation is the mean HSV saturation (0 grey, 1 pure colour) of the pixels that are not almost black (a dark pixel's saturation is noise). It is what is
	// reported before and after the grade; it does not decide it.
	Saturation float64
	// Skin is the part of the pixels that have the colour of skin (0 to 1); SkinChroma is their mean CIELAB chroma C*, 0 when there are too few to say.
	Skin       float64
	SkinChroma float64
}

const (
	// MinSkinShare is the part of the pixels that must be skin for its chroma to count: a frame with a lamp and a bit of arm says nothing about skin.
	MinSkinShare = 0.02
	// darkValue is the HSV value under which a pixel is left out of the mean saturation.
	darkValue = 0.1
	// NaturalSkinChroma is the chroma of skin taken as the reference's when the reference picture shows none (measured on the portrait of the faro cast: 26).
	NaturalSkinChroma = 26.0
	// DefaultGradeTolerance is how much more colourful than the reference's a clip's skin may be before the clip is brought down (1.15 is 15 % more): the
	// clips of the faro videoclip that looked right were at 0.9-1.08 of it and the ones that looked oversaturated at 1.2-1.6.
	DefaultGradeTolerance = 1.15
	// MinGradeFactor is the lowest saturation factor given to a clip: below it the picture turns grey, which is a worse fault than the one corrected.
	MinGradeFactor = 0.5
	// gradeIdle is the factor above which a clip is left as it is: a correction of 2 % is not worth another encode.
	gradeIdle = 0.98
)

// MeasureLook measures the frames together (every pixel of every frame counts once).
func MeasureLook(frames []image.Image) Look {
	var sum, n, skinChroma, skinN, total float64
	for _, img := range frames {
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r16, g16, b16, _ := img.At(x, y).RGBA()
				r, g, bl := float64(r16>>8), float64(g16>>8), float64(b16>>8)
				total++
				hi, lo := math.Max(r, math.Max(g, bl)), math.Min(r, math.Min(g, bl))
				if hi/255 >= darkValue {
					sum += (hi - lo) / hi
					n++
				}
				if isSkin(r, g, bl) {
					skinChroma += chroma(r, g, bl)
					skinN++
				}
			}
		}
	}
	var l Look
	if n > 0 {
		l.Saturation = sum / n
	}
	if total > 0 {
		l.Skin = skinN / total
	}
	if l.Skin >= MinSkinShare && skinN > 0 {
		l.SkinChroma = skinChroma / skinN
	}
	return l
}

// isSkin is the Cb/Cr box of skin tones (Chai and Ngan), whatever the person's skin: it leaves out the colour of the light and keeps the hue.
func isSkin(r, g, b float64) bool {
	y := 0.299*r + 0.587*g + 0.114*b
	cb := 128 - 0.168736*r - 0.331264*g + 0.5*b
	cr := 128 + 0.5*r - 0.418688*g - 0.081312*b
	return y > 40 && cb >= 77 && cb <= 127 && cr >= 133 && cr <= 185
}

// chroma is the CIELAB chroma C* of an sRGB colour (0 to 255 per channel): how far it is from grey at its own lightness.
func chroma(r, g, b float64) float64 {
	lin := func(c float64) float64 {
		c /= 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	rl, gl, bl := lin(r), lin(g), lin(b)
	x := (0.4124*rl + 0.3576*gl + 0.1805*bl) / 0.95047
	y := 0.2126*rl + 0.7152*gl + 0.0722*bl
	z := (0.0193*rl + 0.1192*gl + 0.9505*bl) / 1.08883
	f := func(t float64) float64 {
		if t > 0.008856 {
			return math.Cbrt(t)
		}
		return 7.787*t + 16.0/116
	}
	return math.Hypot(500*(f(x)-f(y)), 200*(f(y)-f(z)))
}

// GradeLimit is the skin chroma a clip may have: the reference's (NaturalSkinChroma when it shows none) times tolerance (DefaultGradeTolerance when 0).
func GradeLimit(ref Look, tolerance float64) float64 {
	if tolerance <= 0 {
		tolerance = DefaultGradeTolerance
	}
	limit := ref.SkinChroma
	if limit <= 0 {
		limit = NaturalSkinChroma
	}
	return limit * tolerance
}

// GradeFactor is the first guess of the `eq=saturation` factor that brings the skin of a clip down to the limit: the limit over the clip's skin chroma, never
// lower than MinGradeFactor, and 1 when the clip needs no correction (it shows no skin, it is within the limit or the factor would be over gradeIdle). The
// chroma of the skin does not fall in step with the factor (as a picture loses colour more of its pixels count as skin, and the pixels that were too red to
// count come in), so the pipeline checks the guess on the frames and lowers it until the measured chroma is at the limit or the factor is at the floor.
func GradeFactor(clip, ref Look, tolerance float64) float64 {
	if clip.SkinChroma <= 0 {
		return 1
	}
	limit := GradeLimit(ref, tolerance)
	if clip.SkinChroma <= limit {
		return 1
	}
	f := math.Max(limit/clip.SkinChroma, MinGradeFactor)
	if f > gradeIdle {
		return 1
	}
	return math.Round(f*1000) / 1000
}

// SaturationFilter is the video filter that applies a factor.
func SaturationFilter(factor float64) string { return fmt.Sprintf("eq=saturation=%.3f", factor) }

// GradeArgs are the ffmpeg arguments that write in the clip with the video's saturation scaled by factor and the sound copied as it is.
func GradeArgs(in string, factor float64, out string) []string {
	return []string{"-y", "-v", "error", "-i", in, "-map", "0:v:0", "-map", "0:a?", "-vf", SaturationFilter(factor),
		"-c:v", "libx264", "-preset", "medium", "-crf", "18", "-pix_fmt", "yuv420p", "-c:a", "copy", "-movflags", "+faststart", out}
}
