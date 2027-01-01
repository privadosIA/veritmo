package looks

import (
	"context"
	"strings"
	"testing"
)

// Every movement of the figure is drawn in both looks with no warning.
func TestEveryMovementOfTheFigure(t *testing.T) {
	if n := len(Does()); n != 42 {
		t.Errorf("%d movements", n)
	}
	for _, f := range formats {
		for look := range Kits {
			var scenes []Scene
			var code []string
			for i, does := range Does() {
				scenes = append(scenes, Scene{Start: float64(i * 3), End: float64(i*3 + 3)})
				code = append(code, "look.shot({name:'"+[]string{"orbit", "reveal"}[i%2]+"'});look.shape({name:'figure', does:'"+does+"'});")
			}
			sg := song()
			sg.Scenes, sg.Duration, sg.Vertical = scenes, float64(3*len(scenes)), f.tall
			p, err := Page(look, sg, code)
			if err != nil {
				t.Fatal(err)
			}
			s := session(t, p)
			for i := range scenes {
				frame(t, s, float64(i*3)+2)
			}
			if w := warnings(t, s); len(w) > 0 || len(s.Problems()) > 0 {
				t.Errorf("%s %s: %v %v", f.name, look, w, s.Problems())
			}
		}
	}
}

// The figure is the main piece also in two scenes in a row, two can share one, it is the same size beside any thing, and what it cannot do it does not.
func TestTheFigureInAScene(t *testing.T) {
	for _, f := range formats {
		for look := range Kits {
			sg := song()
			sg.Scenes, sg.Duration, sg.Vertical = []Scene{{Start: 0, End: 4}, {Start: 4, End: 8}}, 8, f.tall
			code := []string{
				"look.shot({name:'orbit'});look.shape({name:'house'});look.shape({name:'figure', does:'wave'});look.shape({name:'figure', does:'wave'});",
				"look.shot({name:'reveal'});look.shape({name:'figure', does:'fly', with:'anvil'});",
			}
			p, err := Page(look, sg, code)
			if err != nil {
				t.Fatal(err)
			}
			s := session(t, p)
			frame(t, s, 2)
			var figures, house float64
			n := 0
			for _, piece := range read[shown](t, s, "window.__pieces()").Pieces {
				switch {
				case piece.Name == Figure:
					n++
					figures = max(figures, piece.Box[3]-piece.Box[1])
				case piece.Name == "house":
					house = piece.Box[3] - piece.Box[1]
				}
			}
			if n != 2 || house <= figures {
				t.Errorf("%s: %d figures of %.0f px and a house of %.0f", look, n, figures, house)
			}
			frame(t, s, 6)
			var shots []struct{ Main string }
			if err := s.EvalJSON(context.Background(), "JSON.stringify(window.__shots())", &shots); err != nil {
				t.Fatal(err)
			}
			if len(shots) != 2 || shots[0].Main != Figure || shots[1].Main != Figure {
				t.Errorf("%s: main pieces %v", look, shots)
			}
			w := strings.Join(warnings(t, s), "\n")
			for _, want := range []string{`the figure cannot "fly"`, `the figure cannot hold "anvil"`} {
				if !strings.Contains(w, want) {
					t.Errorf("%s: the warnings lack %q: %s", look, want, w)
				}
			}
		}
	}
}

// A page carries only the takes its scenes name.
func TestAPageCarriesTheTakesItNames(t *testing.T) {
	got := takesOf("look.shape({name:'figure', does:'piano'});")
	// the one it names, the one it does when told nothing, and those a set may have it do instead
	if len(got) != len(used)+1 || got["piano"] == nil || got["sleep"] == nil || got[waits] == nil {
		t.Errorf("takes: %d", len(got))
	}
	if len(takesOf("look.shape({name:'house'});")) != 0 {
		t.Error("a scene with no figure carries takes")
	}
}

func wordsOf(text string, at float64) []Word {
	var out []Word
	for _, w := range strings.Fields(text) {
		out = append(out, Word{Text: w, Start: at, End: at + .4})
		at += .5
	}
	return out
}
