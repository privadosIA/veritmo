package looks

// The picture of each movement of the house alone (add-written-gestures D7): the figure is there, whole, and nothing is asked that the kit has not.
// VERITMO_GESTURE_FRAMES keeps a picture of each to look at.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestThePictureOfEveryMovementOfTheHouse(t *testing.T) {
	for _, look := range []string{Miniature, Diagram} {
		for _, g := range tables.Gestures {
			page, seconds, there, err := GesturePage(look, g.Name)
			if err != nil || !there {
				t.Fatal(look, g.Name, there, err)
			}
			s := session(t, page)
			for _, at := range []float64{.1, seconds * .6, seconds - .1} {
				png := frame(t, s, at)
				points := read[[][2]float64](t, s, "window.__figure()")
				if len(points) == 0 {
					t.Errorf("%s: %s: no figure", look, g.Name)
					break
				}
				for _, q := range points {
					if q[0] < 0 || q[0] > Width || q[1] < 0 || q[1] > Height {
						t.Errorf("%s: %s at %.1f s: the figure leaves the picture at %.0f,%.0f", look, g.Name, at, q[0], q[1])
						break
					}
				}
				if dir := os.Getenv("VERITMO_GESTURE_FRAMES"); dir != "" && at > 1 && at < seconds-1 {
					if err := os.WriteFile(filepath.Join(dir, look+"-"+g.Name+".png"), png, 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			// a shot that takes two things is taken for another, and said
			if w := slices.DeleteFunc(warnings(t, s), func(w string) bool { return strings.Contains(w, "needs two pieces") }); len(w) > 0 {
				t.Errorf("%s: %s: %v", look, g.Name, w)
			}
			s.Close()
		}
	}
	if _, _, there, _ := GesturePage(Miniature, "fly"); there {
		t.Error("a movement there is not has a page")
	}
}
