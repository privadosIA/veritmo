package musicmotion

import (
	"encoding/json"
	"testing"

	"veritmo/internal/music/musicmotion/looks"
)

// When the words of a song change, a scene that sings the same keeps what it had, at its new time.
func TestAScenThatSingsTheSameIsKept(t *testing.T) {
	scene := func(start float64, text, metaphor, set string) looks.PlanScene {
		s := looks.PlanScene{Metaphor: metaphor, Objects: []string{"house", "tree", "moon"}, Set: set, Light: "day", By: looks.ByModel}
		s.FilmScene = looks.FilmScene{Start: start, End: start + 4, Lines: []looks.Line{{Words: []looks.Word{{Text: text, Start: start, End: start + 1}}}}}
		return s
	}
	old := looks.Plan{Story: "a story", Scenes: []looks.PlanScene{scene(0, "hola", "one", "room"), scene(4, "adiós", "two", "street")}}
	// a new line at the start, the first one gone, the second a bit later
	next := looks.Plan{Scenes: []looks.PlanScene{scene(0, "nuevo", "by rule", "field"), scene(5, "Adiós", "by rule", "field")}}

	plan, n := KeepScenes(old, next)
	if n != 1 || plan.Scenes[1].Metaphor != "two" || plan.Scenes[1].Set != "street" || plan.Scenes[1].Start != 5 || plan.Scenes[0].Metaphor != "by rule" || plan.Story != "a story" {
		t.Fatalf("%d kept: %+v", n, plan.Scenes)
	}
}

// What the person chose of the letter stays when the song is cut again: the text of a scene that sings the same, and that of the whole film.
func TestTheLetterStaysWhenTheSongIsCutAgain(t *testing.T) {
	scene := func(start float64, text string) looks.PlanScene {
		s := looks.PlanScene{Objects: []string{"house"}, By: looks.ByRule}
		s.FilmScene = looks.FilmScene{Start: start, End: start + 4, Lines: []looks.Line{{Words: []looks.Word{{Text: text, Start: start, End: start + 1}}}}}
		return s
	}
	said, off := "otra cosa", false
	old := looks.Plan{Letter: &off, Lettering: &looks.Lettering{Font: "inter"}, Scenes: []looks.PlanScene{scene(0, "hola")}}
	old.Scenes[0].Says, old.Scenes[0].Lettering = &said, &looks.Lettering{Big: "none"}

	plan, _ := KeepScenes(old, looks.Plan{Scenes: []looks.PlanScene{scene(2, "nuevo"), scene(6, "hola")}})
	got := plan.Scenes[1]
	if plan.Lettered() || plan.Lettering == nil || got.Says == nil || got.ReadText() != said || got.Lettering == nil || plan.Scenes[0].Says != nil {
		t.Fatalf("%v %+v: %+v", plan.Letter, plan.Lettering, plan.Scenes)
	}
	if w := got.Read(); len(w) != 1 || w[0].Words[0].Start != 6 {
		t.Errorf("it is read at the new time: %+v", w)
	}
}

// A plan says who thought each scene; the "chorus" of older plans is who thought the scene it repeats.
func TestAnOldChorusIsWhoThoughtTheFirst(t *testing.T) {
	var p looks.Plan
	if err := json.Unmarshal([]byte(`{"scenes":[{"by":"model","repeats":-1},{"by":"chorus","repeats":0},{"by":"chorus","repeats":-1}]}`), &p); err != nil {
		t.Fatal(err)
	}
	if got := []string{p.Scenes[1].By, p.Scenes[2].By}; got[0] != looks.ByModel || got[1] != looks.ByRule {
		t.Errorf("by %v", got)
	}
}
