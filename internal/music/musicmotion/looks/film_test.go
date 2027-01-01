package looks

import (
	"bytes"
	"context"
	"image/png"
	"slices"
	"strings"
	"testing"
	"unicode"

	"veritmo/internal/video/motion"
)

func filmPlan(t *testing.T, look string) (Plan, Song) {
	t.Helper()
	texts := []string{"camino a casa bajo la luna", "bailo en la cocina", "tu guitarra suena", "la lluvia en la ventana", "miro el reloj parado", "adiós a la ciudad"}
	var scenes []FilmScene
	var beats []float64
	for i, text := range texts {
		scenes = append(scenes, FilmScene{Start: float64(i * 4), End: float64(i*4 + 4), Repeats: -1, Lines: []Line{{Words: wordsOf(text, float64(i*4))}}})
	}
	for b := 0.0; b < 24; b += 0.5 {
		beats = append(beats, b)
	}
	plan, _, err := MakePlan(context.Background(), PlanInput{Look: look, Title: "t", Scenes: scenes}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return plan, SongOf(plan, 24, 120, beats)
}

func browserPath(t *testing.T) string {
	t.Helper()
	b, err := motion.Find("")
	if err != nil {
		t.Skip(err)
	}
	return b.Path
}

// wordsOnScreen draws a few moments of scene i and says what is wrong: a warning or an error of the page, a frame of one colour, or a word of
// its lines that is never written.
func wordsOnScreen(t *testing.T, look string, song Song, codes []string, i int, history []Shown) (problems []string) {
	t.Helper()
	page, err := ScenePage(look, song, codes[:i+1], i, history)
	if err != nil {
		t.Fatal(err)
	}
	s := session(t, page)
	for f := range 4 {
		img, err := png.Decode(bytes.NewReader(frame(t, s, page.Duration*(float64(f)+0.75)/4)))
		if err != nil {
			t.Fatal(err)
		}
		flat, first := true, img.At(0, 0)
		for y := 0; flat && y < Height; y += 7 {
			for x := 0; flat && x < Width; x += 7 {
				flat = img.At(x, y) == first
			}
		}
		if flat {
			problems = append(problems, "a frame is of a single colour")
		}
	}
	var words []struct {
		Scene int
		Text  string
	}
	if err := s.EvalJSON(context.Background(), "JSON.stringify(window.__words())", &words); err != nil {
		t.Fatal(err)
	}
	written := map[string]bool{}
	for _, w := range words {
		if w.Scene == i+1 {
			written[letters(w.Text)] = true
		}
	}
	for _, l := range song.Scenes[i].Lines {
		for _, w := range l.Words {
			if !written[letters(w.Text)] {
				problems = append(problems, "never written: "+w.Text)
			}
		}
	}
	for _, w := range warnings(t, s) {
		if !strings.Contains(w, "needs two pieces") { // a shot that asks for two gives way to one that does with what there is
			problems = append(problems, w)
		}
	}
	return append(problems, s.Problems()...)
}

func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// The scenes of the fixed rule draw, in both looks, and write every word.
func TestTheRuleWritesScenesThatDraw(t *testing.T) {
	browser := browserPath(t)
	for look := range Kits {
		plan, song := filmPlan(t, look)
		var codes []string
		for _, s := range plan.Scenes {
			codes = append(codes, RuleCode(look, s))
		}
		history, err := History(context.Background(), browser, look, song, codes)
		if err != nil || len(history) != len(codes) {
			t.Fatal(look, err, history)
		}
		for i := range codes {
			if problems := wordsOnScreen(t, look, song, codes, i, history); len(problems) > 0 {
				t.Errorf("%s: scene %d: %v\n%s", look, i+1, problems, codes[i])
			}
		}
	}
}

// Drawn scene by scene a film is the same as drawn whole, joins included, and how each scene ends is told alike by both.
func TestSceneByScene(t *testing.T) {
	browser := browserPath(t)
	for look := range Kits {
		plan, song := filmPlan(t, look)
		var codes []string
		for _, s := range plan.Scenes {
			codes = append(codes, RuleCode(look, s))
		}
		history, err := History(context.Background(), browser, look, song, codes)
		if err != nil {
			t.Fatal(err)
		}
		whole, err := Page(look, song, codes)
		if err != nil {
			t.Fatal(err)
		}
		w := session(t, whole)
		frame(t, w, 1)
		for i, got := range read[[]Shown](t, w, "window.__shots()") {
			if got.Shot != history[i].Shot || got.Main != history[i].Main || !slices.Equal(got.Kept, history[i].Kept) {
				t.Errorf("%s: scene %d ends %+v drawn whole and %+v told", look, i+1, got, history[i])
			}
		}
		for i := range codes {
			p, err := ScenePage(look, song, codes, i, history)
			if err != nil {
				t.Fatal(err)
			}
			one := session(t, p)
			frame(t, one, 0.5)
			start, length := song.Scenes[i].Start, song.Scenes[i].End-song.Scenes[i].Start
			for _, at := range []float64{0, 1.5, length - 0.4} {
				a, b := frame(t, w, start+at), frame(t, one, at)
				if d := pixelsApart(a, b); d > 400 {
					t.Errorf("%s: scene %d at %.1f s: %d pixels differ from the film drawn whole", look, i+1, at, d)
				}
			}
			one.Close()
		}
	}
}

// pixelsApart counts the pixels that differ by more than a smoothed edge does.
func pixelsApart(a, b []byte) int {
	x, errA := png.Decode(bytes.NewReader(a))
	y, errB := png.Decode(bytes.NewReader(b))
	if errA != nil || errB != nil || x.Bounds() != y.Bounds() {
		return 1 << 30
	}
	n := 0
	r := x.Bounds()
	for py := r.Min.Y; py < r.Max.Y; py++ {
		for px := r.Min.X; px < r.Max.X; px++ {
			r1, g1, b1, _ := x.At(px, py).RGBA()
			r2, g2, b2, _ := y.At(px, py).RGBA()
			for _, d := range [3]int{int(r1>>8) - int(r2>>8), int(g1>>8) - int(g2>>8), int(b1>>8) - int(b2>>8)} {
				if d > 24 || d < -24 {
					n++
					break
				}
			}
		}
	}
	return n
}
