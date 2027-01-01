package looks

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// brightness is the mean light, from 0 to 255, of the rows from and until of a picture.
func brightness(t *testing.T, raw []byte, from, until int) float64 {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	sum, n := 0.0, 0
	for y := from; y < until; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			sum += float64(r>>8+g>>8+b>>8) / 3
			n++
		}
	}
	return sum / float64(n)
}

// When a light going out darkens a drawn scene, the shade reaches the edge the line is written on, and the line can still be read.
func TestTheShadeReachesTheEdgeUnderTheLine(t *testing.T) {
	for _, place := range []string{PlaceBelow, PlaceAbove} {
		shot := func(act string) []byte {
			p := Plan{Look: Diagram, Lettering: &Lettering{Place: place}, Scenes: []PlanScene{{Set: "street", Light: "day"}}}
			p.Scenes[0].FilmScene = FilmScene{Start: 0, End: 4, Lines: []Line{{Words: wordsOf("una luz en la casa", 0.2)}}}
			song := SongOf(p, 4, 100, nil)
			codes := []string{fmt.Sprintf("look.shot({name:'orbit'});look.shape({name:'figure',does:'wait'});look.shape({name:'streetlamp'%s});look.words(scene.lines[0], {});", act)}
			pg, err := Page(Diagram, song, codes)
			if err != nil {
				t.Fatal(err)
			}
			s := session(t, pg)
			defer s.Close()
			return frame(t, s, 3)
		}
		plain, shaded := shot(""), shot(",act:'goes-out'")
		if keep := os.Getenv("KEEP_SHADE"); keep != "" {
			_ = os.WriteFile(filepath.Join(keep, place+"-plain.png"), plain, 0o644)
			_ = os.WriteFile(filepath.Join(keep, place+"-shaded.png"), shaded, 0o644)
		}
		edge, far := [2]int{712, 718}, [2]int{2, 8}
		if place == PlaceAbove {
			edge, far = far, edge
		}
		atEdge := brightness(t, plain, edge[0], edge[1]) - brightness(t, shaded, edge[0], edge[1])
		away := brightness(t, plain, far[0], far[1]) - brightness(t, shaded, far[0], far[1])
		if away < 10 || atEdge < 0.8*away {
			t.Errorf("line %s: the edge under it darkens %.1f and the other %.1f", place, atEdge, away)
		}
	}
}
