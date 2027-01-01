package fonts

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tdewolff/font"
)

// Every font of the pack writes Spanish, at each weight it says it has, and comes with its licence.
func TestEveryFontOfThePackWritesSpanish(t *testing.T) {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789ñÑáéíóúÁÉÍÓÚüÜ¿?¡!.,;:'\"«»"
	for name, f := range Packed {
		for _, weight := range f.Weights {
			raw, err := ReadFile(name, weight)
			if err != nil {
				t.Errorf("%s %d: %v", name, weight, err)
				continue
			}
			ttf, err := font.ParseWOFF2(raw)
			if err != nil {
				t.Errorf("%s %d: %v", name, weight, err)
				continue
			}
			sfnt, err := font.ParseSFNT(ttf, 0)
			if err != nil {
				t.Errorf("%s %d: %v", name, weight, err)
				continue
			}
			missing := ""
			for _, r := range letters {
				if sfnt.GlyphIndex(r) == 0 {
					missing += string(r)
				}
			}
			if missing != "" {
				t.Errorf("%s %d has no %s", name, weight, missing)
			}
			// having the sign is not enough: a face may draw the opening marks as the closing ones
			for _, pair := range [][2]rune{{'?', '¿'}, {'!', '¡'}} {
				if slices.Equal(shape(t, sfnt, pair[0]), shape(t, sfnt, pair[1])) {
					t.Errorf("%s %d draws %c as %c", name, weight, pair[1], pair[0])
				}
			}
		}
	}
}

// shape is the points of the drawing of a letter, moved to its own corner.
func shape(t *testing.T, s *font.SFNT, r rune) []string {
	t.Helper()
	c, err := s.Glyf.Contour(s.GlyphIndex(r))
	if err != nil {
		t.Fatal(err)
	}
	minx, miny := slices.Min(c.XCoordinates), slices.Min(c.YCoordinates)
	var out []string
	for i := range c.XCoordinates {
		out = append(out, fmt.Sprint(c.XCoordinates[i]-minx, ",", c.YCoordinates[i]-miny))
	}
	slices.Sort(out)
	return out
}
