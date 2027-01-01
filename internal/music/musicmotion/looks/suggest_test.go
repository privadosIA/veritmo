package looks

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
)

// answers is a model that always answers the same.
type answers string

func (a answers) Ask(context.Context, string, string, int) (string, error) { return string(a), nil }

// threeScenes is a plan of a film with a scene in a room between two others.
func threeScenes(look string) Plan {
	var p Plan
	p.Look = look
	for i, shot := range []string{"orbit", "close", "low"} {
		s := lineOf("y el tiempo dice adiós")
		s.Objects, s.Does, s.Shot, s.Join, s.Set, s.Light = []string{Figure, "window"}, "think", shot, "window", "room", "day"
		s.Repeats = -1
		s.Start, s.End = float64(i*4), float64(i*4+4)
		p.Scenes = append(p.Scenes, s)
	}
	return p
}

func suggestFor(t *testing.T, look, say, reply string) (PlanScene, []string) {
	t.Helper()
	p := threeScenes(look)
	got, err := Suggest(t.Context(), p, 1, say, answers(reply))
	if err != nil {
		t.Fatal(err)
	}
	s, left := got.Scene, got.LeftOut
	p.Scenes[1] = s
	if problems := p.Check(); len(problems) > 0 {
		t.Errorf("%s %q: the scene cannot be drawn: %v", look, say, problems)
	}
	return s, left
}

// What the sentence says a thing does is done, whatever the model answered, where the scene is.
func TestWhatASentenceSaysAThingDoesIsDone(t *testing.T) {
	asItWas := `{"does":"","metaphor":"a room","left_out":[]}`
	for say, want := range map[string]map[string]string{
		"que el reloj vaya hacia atrás":             {"clock": "runs-back"},
		"que se apague la farola cuando dice adiós": {"streetlamp": "goes-out"},
		"make the clock run backwards":              {"clock": "runs-back"},
		"the lamp post goes out, streetlamp off":    {"streetlamp": "goes-out"},
		"que se pare el reloj":                      {"clock": "stops"},
		"que se abra la puerta":                     {"door": "opens"},
		"que el corazón se rompa":                   {"heart": "breaks"},
		"that the train crosses":                    {"train": "crosses"},
		"que el reloj no se pare":                   nil,
		"sin que se apague la farola":               nil,
	} {
		for look := range Kits {
			s, _ := suggestFor(t, look, say, asItWas)
			for piece, act := range want {
				if s.Acts[piece] != act || !slices.Contains(s.Objects, piece) || s.Set != "room" {
					t.Errorf("%s %q: %v in the %s, acts %v", look, say, s.Objects, s.Set, s.Acts)
				}
			}
			if want == nil && len(s.Acts) > 0 {
				t.Errorf("%s %q: %v", look, say, s.Acts)
			}
			if !slices.Contains(s.Objects, Figure) {
				t.Errorf("%s %q: the figure left", look, say)
			}
		}
	}
}

// A movement goes to the thing named closest to it, one nobody asked for is left out with what came only to do it, and a thing called by its name
// is there even when the model forgot it.
func TestASuggestionKeepsToWhatWasAsked(t *testing.T) {
	for _, c := range []struct {
		say, answer string
		objects     []string
		acts        map[string]string
	}{
		{"playing the piano while a balloon floats away", `{}`, []string{Figure, "window", "balloon"}, map[string]string{"balloon": "floats"}},
		{"let the house lights go on", `{}`, []string{Figure, "window", "house"}, map[string]string{"house": "goes-on"}},
		{"que salga un dragón volando", `{"objects":["figure","clock"],"acts":{"clock":"stops"}}`, []string{Figure, "window"}, nil},
		{"the figure writes at the window", `{"objects":["figure"],"does":"write"}`, []string{Figure, "window"}, nil},
		{"make the clock run backwards", `{}`, []string{Figure, "window", "clock"}, map[string]string{"clock": "runs-back"}},
		{"que el coche corra", `{}`, []string{Figure, "window", "car"}, nil},
		{"quita la ventana y pon una rosa", `{}`, []string{Figure, "rose"}, nil},
		{"que se apague la luz", `{}`, []string{Figure, "window", "lantern"}, map[string]string{"lantern": "goes-out"}},
	} {
		s, _ := suggestFor(t, Miniature, c.say, c.answer)
		if !slices.Equal(s.Objects, c.objects) || !maps.Equal(s.Acts, c.acts) {
			t.Errorf("%q: %v acting %v, wanted %v acting %v", c.say, s.Objects, s.Acts, c.objects, c.acts)
		}
	}
}

func TestASuggestedSceneIsPutRight(t *testing.T) {
	// the place, the camera and the things of the answer count for nothing: only what the sentence says
	s, left := suggestFor(t, Miniature, "que esté triste, viendo llover por la ventana",
		`{"set":"street","light":"rain","does":"window","objects":["figure","window"],"acts":{},"shot":"orbit","left_out":[]}`)
	if s.Set != "room" || s.Light != "rain" || s.Does != "window" || len(left) != 0 {
		t.Errorf("%s %s, does %q, left out %v", s.Set, s.Light, s.Does, left)
	}
	if s.Shot != "close" {
		t.Errorf("the shot of a neighbour was taken: %q", s.Shot)
	}
	s, left = suggestFor(t, Miniature, "un dragón y el reloj parado",
		`{"set":"room","objects":["figure","dragon","reloj"],"acts":{"Reloj":"se para"},"does":"volar","shot":"nope","light":"purple","left_out":"un dragón"}`)
	if !slices.Equal(left, []string{"un dragón"}) || !maps.Equal(s.Acts, map[string]string{"clock": "stops"}) || s.Does != "think" || s.Light != "day" || s.Shot != "close" {
		t.Errorf("left out %v, acts %v, does %q, %s, %s", left, s.Acts, s.Does, s.Light, s.Shot)
	}
	if _, left = suggestFor(t, Diagram, "a dragon", `{"left_out":[]}`); !slices.Equal(left, []string{"a dragon"}) {
		t.Errorf("what was named and there is not: %v", left)
	}
	s, left = suggestFor(t, Miniature, "que el reloj vaya hacia atrás", `{"objects":["figure","clock"],"left_out":["el reloj hacia atrás"]}`)
	if len(left) != 0 || s.Acts["clock"] != "runs-back" {
		t.Errorf("left out what is done: %v %v", left, s.Acts)
	}
	if s, _ = suggestFor(t, Miniature, "solo el reloj, sin figura", `{"set":"room","does":"think","objects":["clock"]}`); slices.Contains(s.Objects, Figure) || s.Does != "" {
		t.Errorf("the figure was not taken away: %v %q", s.Objects, s.Does)
	}
}

func TestASuggestionWithNoSceneIsAnError(t *testing.T) {
	_, err := Suggest(t.Context(), threeScenes(Miniature), 1, "algo", answers("no scene today"))
	if err == nil || !strings.Contains(err.Error(), "did not answer with a scene") {
		t.Error(err)
	}
}
