package looks

import (
	"context"
	"strings"
	"testing"
)

// theScene opens one scene of four seconds in a set, written by code, wide unless it is told vertical.
func theScene(t *testing.T, look, set, code string, tall ...bool) (Song, func(at float64), func(js string, into any)) {
	t.Helper()
	codes := []string{code}
	song, history := staged(t, look, []PlanScene{{Set: set, Light: "night"}}, codes, tall...)
	p, err := ScenePage(look, song, codes, 0, history)
	if err != nil {
		t.Fatal(err)
	}
	s := session(t, p)
	return song, func(at float64) { frame(t, s, at) }, func(js string, into any) {
		t.Helper()
		if err := s.EvalJSON(context.Background(), "JSON.stringify("+js+")", into); err != nil {
			t.Fatal(err)
		}
	}
}

// The things a scene brings have an inside: the wall is not seen through them. A thing of lines alone stays of lines.
func TestANamedThingIsSolid(t *testing.T) {
	for _, f := range formats {
		for look, paper := range map[string]string{Comic: "#3b5bb5", Diagram: ""} {
			_, draw, eval := theScene(t, look, "room", "look.shape({name:'balloon'});look.shape({name:'globe'});look.shape({name:'ladder'});look.words(scene.lines[0], {});", f.tall)
			draw(2)
			var fills map[string][]string
			eval(`Object.fromEntries(['balloon','globe','ladder'].map(function (n) { return [n, Array.from(document.querySelectorAll('#cam0 g[data-piece="' + n + '"] > path'))
			.filter(function (p) { return !p.hasAttribute('pathLength') && p.getAttribute('stroke') === 'none'; }).map(function (p) { return p.getAttribute('fill'); })]; }))`, &fills)
			for _, n := range []string{"balloon", "globe"} {
				if len(fills[n]) == 0 || paper != "" && strings.EqualFold(fills[n][0], paper) {
					t.Errorf("%s: the %s has no inside of its own: %v", look, n, fills[n])
				}
			}
			if len(fills["ladder"]) > 0 {
				t.Errorf("%s %s: the ladder is a board: %v", f.name, look, fills["ladder"])
			}
		}
	}
}

// What the letter brings is never under a thing of the set.
func TestAThingIsNeverUnderTheFurniture(t *testing.T) {
	for _, f := range formats {
		for _, look := range []string{Comic, Diagram} {
			for _, set := range []string{"room", "studio", "stage", "beach"} {
				for _, does := range []string{"write", "piano", "walk-slow", "wait"} {
					_, draw, eval := theScene(t, look, set, "look.shape({name:'figure', does:'"+does+"'});look.shape({name:'heart'});look.words(scene.lines[0], {});", f.tall)
					draw(2)
					var over []string
					eval(`(function () {
					var heart = document.querySelector('#cam0 g[data-piece="heart"]');
					if (!heart || heart.style.display === 'none' || !heart.firstChild) return [];
					var a = heart.getBoundingClientRect();
					return Array.from(document.querySelectorAll('#cam0 g[data-piece]')).filter(function (g) {
						var b = g.getBoundingClientRect();
						return (heart.compareDocumentPosition(g) & Node.DOCUMENT_POSITION_FOLLOWING) && g.getAttribute('data-piece') !== 'heart' &&
							a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
					}).map(function (g) { return g.getAttribute('data-piece'); });
				})()`, &over)
					if len(over) > 0 {
						t.Errorf("%s %s in the %s, %s: %v over the heart", f.name, look, set, does, over)
					}
				}
			}
		}
	}
}

// Nor behind one in the miniature.
func TestAThingIsNeverBehindTheFurnitureOfTheMiniature(t *testing.T) {
	for _, f := range formats {
		for _, set := range []string{"room", "studio", "stage", "beach"} {
			for _, does := range []string{"write", "piano", "walk-slow", "wait"} {
				_, draw, eval := theScene(t, Miniature, set, "look.shape({name:'figure', does:'"+does+"'});look.shape({name:'heart'});look.words(scene.lines[0], {});", f.tall)
				for _, at := range []float64{0.5, 2, 3.5} {
					draw(at)
					var behind []string
					eval("window.__behind()", &behind)
					if len(behind) > 0 {
						t.Errorf("%s: the %s, %s, at %.1f s: %v behind a thing of the set", f.name, set, does, at, behind)
					}
				}
			}
		}
	}
}

// What stands on the floor near a figure that walks is put to a side of its way, never where it would be left between its legs.
func TestAThingIsAsideOfAWalk(t *testing.T) {
	_, _, eval := theScene(t, Diagram, "room", "look.shape({name:'figure', does:'walk-slow'});look.words(scene.lines[0], {});")
	for _, set := range Sets {
		for run := range 3 {
			var got struct {
				X, From, To float64
			}
			eval(`(function () {
				var l = Looks.sets.stage({ set: '`+set+`', light: 'day', shot: 'travelling', main: 'figure', run: `+string(rune('0'+run))+`, duration: 6, word: 1,
					pieces: [{ name: 'figure', o: { does: 'walk-slow' } }, { name: 'heart', o: {} }] });
				var walk = Looks.sets.travel(l), at = l.places[1];
				return walk && at && !at.hidden ? { X: at.x, From: walk.from, To: walk.to } : { X: -100, From: 0, To: 0 };
			})()`, &got)
			if got.X != -100 && got.X > got.From-0.3 && got.X < got.To+0.3 {
				t.Errorf("%s, run %d: the heart at %.2f is in the way of a walk from %.2f to %.2f", set, run, got.X, got.From, got.To)
			}
		}
	}
}

// Who lies on the bed lies on a mattress: it is as long as they are, and they rest on it.
func TestTheBedHasItsMattress(t *testing.T) {
	for _, f := range formats {
		for _, look := range []string{Comic, Diagram} {
			_, draw, eval := theScene(t, look, "room", "look.shape({name:'figure', does:'sleep'});look.words(scene.lines[0], {});", f.tall)
			draw(2)
			var got struct{ Figure, Bed [4]float64 }
			eval(`(function () {
			var box = function (n) { var b = document.querySelector('#cam0 ' + n).getBoundingClientRect(); return [b.left, b.top, b.right, b.bottom]; };
			var figure = Array.from(document.querySelectorAll('#cam0 g')).filter(function (g) { return g.pose; })[0].getBoundingClientRect();
			return { Figure: [figure.left, figure.top, figure.right, figure.bottom], Bed: box('g[data-piece="bed-lain"]') };
		})()`, &got)
			f, b := got.Figure, got.Bed
			if b[0] > f[0] || b[2] < f[2] {
				t.Errorf("%s: the bed %v is shorter than who lies on it %v", look, b, f)
			}
			if b[3] < f[3]+10 {
				t.Errorf("%s: nothing of the bed %v is seen under who lies on it %v", look, b, f)
			}
		}
	}
}
