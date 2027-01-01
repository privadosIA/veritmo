package looks

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type stubAsker string

func (s stubAsker) Ask(context.Context, string, string, int) (string, error) { return string(s), nil }

// sungScenes is a film of one scene for each text; an empty text is a part where nobody sings.
func sungScenes(texts ...string) []FilmScene {
	var out []FilmScene
	for i, text := range texts {
		s := FilmScene{Start: float64(i * 4), End: float64(i*4 + 4), Repeats: -1}
		if text != "" {
			s.Lines = []Line{{Words: wordsOf(text, float64(i*4))}}
		}
		out = append(out, s)
	}
	return out
}

// whoWhatWhere checks what every plan of the server keeps to, whatever the model answered.
func whoWhatWhere(t *testing.T, p Plan) {
	t.Helper()
	if faults := p.Check(); len(faults) > 0 {
		t.Errorf("the plan breaks: %v", faults)
	}
	n, with := len(p.Scenes), 0
	for i, s := range p.Scenes {
		figure := slices.Contains(s.Objects, Figure)
		if figure {
			with++
			if s.Objects[0] != Figure || !canDo(s.Set, s.Does) {
				t.Errorf("scene %d: %v, does %q in the %s", i+1, s.Objects, s.Does, s.Set)
			}
			if len(s.Lines) == 0 && s.Does == "sing" {
				t.Errorf("scene %d: nobody sings and the figure only does %q", i+1, s.Does)
			}
		} else if i == 0 || i == n-1 || len(s.Lines) == 0 || i > 0 && !slices.Contains(p.Scenes[i-1].Objects, Figure) {
			t.Errorf("scene %d has no figure: %v", i+1, s.Objects)
		}
		if len(s.Objects) > mostObjects {
			t.Errorf("scene %d brings %v", i+1, s.Objects)
		}
		symbols := 0
		for _, o := range s.Objects {
			if !slices.Contains(setOf(s.Set).Admits, o) {
				t.Errorf("scene %d: the %s does not admit %s", i+1, s.Set, o)
			}
			if slices.Contains(tables.Symbols, o) {
				symbols++
			}
		}
		if symbols > 1 {
			t.Errorf("scene %d has %d symbols: %v", i+1, symbols, s.Objects)
		}
		if i > 0 && s.Shot == p.Scenes[i-1].Shot {
			t.Errorf("scenes %d and %d have the same shot", i, i+1)
		}
		if len(s.Lines) == 0 && !slices.Contains(silentShots, s.Shot) {
			t.Errorf("scene %d: nobody sings and the camera does not go forward (%s)", i+1, s.Shot)
		}
		if s.Word != "" && !standsFor(p.Look, s) {
			t.Errorf("scene %d writes %q large over %v", i+1, s.Word, s.Objects)
		}
	}
	looks := 0
	for i, s := range p.Scenes {
		if !slices.Contains(s.Objects, Figure) {
			continue
		}
		asked := verseDoes(s.Set, plainWords(s.Text()))
		if looking(s.Does) {
			looks++
		}
		// with nothing asked by the line, it does something of the set
		if s.Does != asked && s.Does != variants[asked] && !slices.Contains(setOf(s.Set).Does, s.Does) && s.Does != "turn" && s.Does != "walk" {
			t.Errorf("scene %d: nothing asks the figure to %q in the %s", i+1, s.Does, s.Set)
		}
		if i > 0 && slices.Contains(p.Scenes[i-1].Objects, Figure) && family(s.Does) == family(p.Scenes[i-1].Does) &&
			(asked == "" || verseDoes(p.Scenes[i-1].Set, plainWords(p.Scenes[i-1].Text())) == "") {
			t.Errorf("scenes %d and %d: the same movement twice (%s, %s)", i, i+1, p.Scenes[i-1].Does, s.Does)
		}
	}
	if looks*5 > n {
		t.Errorf("the figure only looks in %d of %d scenes", looks, n)
	}
	if with*3 < n*2 {
		t.Errorf("the figure is in %d of %d scenes", with, n)
	}
}

// A model that leaves the figure out, sits who dances, puts a bed in the street and three symbols on a table is put right.
func TestWhatAPlanKeepsToWhateverTheModelSays(t *testing.T) {
	scenes := sungScenes("", "i'm dancing in the street", "walking all night long", "close my eyes and go", "the moon and the stars", "a heart of gold", "", "")
	for i := range scenes {
		scenes[i].Section = "Verse" // one part, in the street
	}
	var answers []map[string]any
	for i := range scenes {
		answers = append(answers, map[string]any{"n": i + 1, "metaphor": "the heart beside a lighthouse", "objects": []string{"bed", "heart", "star"},
			"shot": "close", "join": "window", "does": "sitting"})
	}
	raw, err := json.Marshal(map[string]any{"story": "s", "place": "p", "thread": "umbrella", "scenes": answers,
		"places": []Place{{"verse", "street", "night"}}})
	if err != nil {
		t.Fatal(err)
	}
	for look := range Kits {
		p, _, err := MakePlan(context.Background(), PlanInput{Look: look, Scenes: scenes}, stubAsker(raw))
		if err != nil {
			t.Fatal(err)
		}
		whoWhatWhere(t, p)
		for i, want := range map[int]string{1: "dance-1", 2: "walk", 3: "think"} {
			if s := p.Scenes[i]; s.Does != want {
				t.Errorf("%s: %q: the figure does %q, not %q", look, s.Text(), s.Does, want)
			}
		}
		for i, s := range p.Scenes {
			if look == Miniature && strings.Contains(s.Metaphor, "lighthouse") || s.Set == "street" && slices.Contains(s.Objects, "bed") {
				t.Errorf("%s: scene %d: %q %v", look, i+1, s.Metaphor, s.Objects)
			}
		}
	}
}

// In a room the closed eyes are a sleep on its bed, and a chorus that comes back adds nothing: another shot and another movement.
func TestAChorusThatComesBackAddsNothing(t *testing.T) {
	scenes := sungScenes("city lights", "close your eyes", "city lights", "so long")
	scenes[2].Repeats = 0
	for i, tag := range []string{"Chorus", "Verse", "Chorus", "Verse"} {
		scenes[i].Section = tag
	}
	answer := `{"places":[{"part":"chorus","set":"studio","light":"day"},{"part":"verse","set":"room","light":"night"}],"story":"s","place":"p","thread":"clock","scenes":[` +
		`{"n":1,"objects":["figure","clock"],"does":"wave","shot":"orbit"},{"n":2,"objects":["figure"],"does":"wave","shot":"low"},{"n":4,"objects":["figure"],"does":"wave","shot":"orbit"}]}`
	p, _, err := MakePlan(context.Background(), PlanInput{Look: Miniature, Scenes: scenes}, stubAsker(answer))
	if err != nil {
		t.Fatal(err)
	}
	whoWhatWhere(t, p)
	first, again := p.Scenes[0], p.Scenes[2]
	for _, o := range again.Objects {
		if o != Figure && !slices.Contains(first.Objects, o) {
			t.Errorf("the chorus comes back with more: %v, then %v", first.Objects, again.Objects)
		}
	}
	if again.Shot == first.Shot || again.Does == first.Does {
		t.Errorf("the chorus comes back the same: %s %s, then %s %s", first.Shot, first.Does, again.Shot, again.Does)
	}
	if p.Scenes[1].Does != "sleep" {
		t.Errorf("closed eyes in a room: %q", p.Scenes[1].Does)
	}
}

// A scene left with nothing to show is the figure's: the kit does not send the camera to look at a picture on the wall.
func TestAnEmptySceneIsTheFigures(t *testing.T) {
	answer := `{"places":[{"part":"verse","set":"room","light":"night"}],"story":"s","place":"p","thread":"clock","scenes":[` +
		`{"n":1,"objects":["figure"]},{"n":2,"objects":["cloud"]},{"n":3,"objects":["figure"]}]}`
	p, _, err := MakePlan(context.Background(), PlanInput{Look: Miniature, Scenes: sungScenes("one", "two", "three")}, stubAsker(answer))
	if err != nil {
		t.Fatal(err)
	}
	whoWhatWhere(t, p)
	if s := p.Scenes[1]; !slices.Equal(s.Objects, []string{Figure}) || s.Does == "" {
		t.Errorf("the empty scene: %v %q", s.Objects, s.Does)
	}
}

// A scene the person changed stays as it is, figure or no figure, and the model is told of it.
func TestAScenOfThePersonIsNotTouched(t *testing.T) {
	scenes := sungScenes("one", "two", "three", "four")
	mine := PlanScene{Metaphor: "mine", Objects: []string{"bed", "moon", "tree"}, Shot: "overhead", Join: "window", By: ByPerson, Set: "street", Light: "dawn"}
	ask := &answersInOrder{replies: []string{`{"story":"s","place":"p","thread":"clock","scenes":[]}`}}
	p, _, err := MakePlan(context.Background(), PlanInput{Look: Miniature, Scenes: scenes, Fixed: map[int]PlanScene{1: mine}}, ask)
	if err != nil {
		t.Fatal(err)
	}
	got := p.Scenes[1]
	mine.FilmScene = got.FilmScene
	if a, b := fmt.Sprintf("%+v", got), fmt.Sprintf("%+v", mine); a != b {
		t.Errorf("the person's scene changed:\n%s\n%s", a, b)
	}
	if !strings.Contains(ask.asked[0], "= 2.") || !strings.Contains(ask.asked[0], "bed, moon, tree") {
		t.Errorf("the model is not told of it:\n%s", ask.asked[0])
	}
	if p.Scenes[0].Shot == "overhead" || p.Scenes[2].Shot == "overhead" {
		t.Errorf("its neighbours have its shot: %s %s", p.Scenes[0].Shot, p.Scenes[2].Shot)
	}
}

// Words the aligner crams together are not sung there.
func TestAScrammedLineIsNotSung(t *testing.T) {
	l := span{words: wordsOf("con cada acorde con cada palabra", 0), start: 0, end: 0.76}
	for i := range l.words {
		l.words[i].Start, l.words[i].End = 0.1, 0.15
	}
	l.words[5].End = 0.8
	if sung(l) {
		t.Error("six words in three quarters of a second are taken as sung")
	}
}

// The tables the plan and the screen read say of the sets and the shots what the kit draws.
func TestTheTablesAreTheKits(t *testing.T) {
	song, history := staged(t, Miniature, []PlanScene{{Set: "room", Light: "day"}}, []string{""})
	page, err := ScenePage(Miniature, song, []string{""}, 0, history)
	if err != nil {
		t.Fatal(err)
	}
	s := session(t, page)
	var got struct {
		Shots []string            `json:"shots"`
		Has   map[string][]string `json:"has"`
	}
	if err := s.EvalJSON(context.Background(), `JSON.stringify({shots: Looks.shots.names, has: Object.fromEntries(Looks.sets.names.map(function (n) {
		return [n, Looks.sets.spec(n).fixed.filter(function (f) { return f.use; }).map(function (f) { return f.use; })];
	}))})`, &got); err != nil {
		t.Fatal(err)
	}
	if a, b := slices.Sorted(slices.Values(got.Shots)), slices.Sorted(slices.Values(Shots)); !slices.Equal(a, b) {
		t.Errorf("shots %v, table %v", a, b)
	}
	if len(got.Has) != len(tables.Sets) {
		t.Errorf("%d sets drawn, %d in the table", len(got.Has), len(tables.Sets))
	}
	for name, has := range got.Has {
		if a, b := slices.Sorted(slices.Values(has)), slices.Sorted(slices.Values(setOf(name).Has)); !slices.Equal(a, b) {
			t.Errorf("%s: the kit has %v, the table says %v", name, a, b)
		}
	}
	// every take is a movement of the table, and two more are staged with no take of their own
	if len(tables.Gestures) != len(Does())+2 || gestureOf("window").Name == "" || gestureOf("lean").Name == "" {
		t.Errorf("%d movements named, %d takes", len(tables.Gestures), len(Does()))
	}
	for _, s := range tables.Sets {
		for _, d := range s.Does {
			if !canDo(s.Name, d) {
				t.Errorf("the %s offers %q and cannot do it", s.Name, d)
			}
		}
	}
	for look := range Kits {
		if d, ok := DetailOf(look); !ok || len(d.Pieces) < 40 || len(d.Sets) != len(Sets) {
			t.Errorf("%s: %v %d pieces", look, ok, len(d.Pieces))
		}
	}
}

// In a set a join by a house or a clock does nothing: the page does not fail for it.
func TestAJoinOfTheHouseOrTheClockInASet(t *testing.T) {
	for look := range Kits {
		scenes := []PlanScene{
			{Set: "street", Light: "day", Objects: []string{Figure, "house"}, Does: "walk", Shot: "close"},
			{Set: "street", Light: "day", Objects: []string{Figure, "clock"}, Does: "walk", Shot: "low"},
		}
		codes := []string{
			"look.shape({id:'h', name:'house'});look.portal({id:'h', in: 2});",
			"look.shape({id:'c', name:'clock'});look.hands({id:'c'});look.stretch({in: 2});",
		}
		song, history := staged(t, look, scenes, codes)
		for i := range scenes {
			page, err := ScenePage(look, song, codes, i, history)
			if err != nil {
				t.Fatal(err)
			}
			s := session(t, page)
			frame(t, s, 3.5)
			if w := warnings(t, s); len(w) > 0 || len(s.Problems()) > 0 {
				t.Errorf("%s: scene %d: %v %v", look, i+1, w, s.Problems())
			}
		}
	}
}

// Whatever the body of a scene asks, the page shows what the plan says, and the large word covers none of it.
func TestThePageKeepsToThePlan(t *testing.T) {
	for look := range Kits {
		scenes := []PlanScene{{Set: "room", Light: "rain", Objects: []string{Figure, "clock"}, Does: "dance-1", Shot: "close", Word: "casa"}}
		codes := []string{"look.shot({name:'orbit'});look.shape({name:'bed'});look.shape({name:'tree'});look.rays({at:[0.5,0.2]});look.words(scene.lines[0], {accent:'luz', big:{}});"}
		song, history := staged(t, look, scenes, codes)
		page, err := ScenePage(look, song, codes, 0, history)
		if err != nil {
			t.Fatal(err)
		}
		s := session(t, page)
		for _, at := range []float64{1.6, 2.4, 3.5} {
			frame(t, s, at)
			got := read[shown](t, s, "window.__pieces()")
			var names []string
			var bigs struct{ Boxes [][4]float64 }
			if err := s.EvalJSON(context.Background(), "JSON.stringify(window.__bigs())", &bigs); err != nil {
				t.Fatal(err)
			}
			for _, piece := range got.Pieces {
				names = append(names, piece.Name)
				for _, big := range bigs.Boxes {
					if !apart(big, piece.Box) {
						t.Errorf("%s at %.1f: the large word %v is over the %s %v", look, at, big, piece.Name, piece.Box)
					}
				}
			}
			if slices.Sort(names); !slices.Equal(names, []string{"clock", Figure}) {
				t.Errorf("%s: the page shows %v", look, names)
			}
		}
		if w := warnings(t, s); len(w) > 0 || len(s.Problems()) > 0 {
			t.Errorf("%s: %v %v", look, w, s.Problems())
		}
	}
}

// What a line names and the figure can use, it uses: in a room with no piano of its own too. With nothing named nor said it uses the set.
func TestTheFigureUsesWhatTheLineNames(t *testing.T) {
	for _, c := range []struct {
		set, line, does string
	}{
		{"room", "donde la luz se mezcla con el sonido de un piano", "piano"},
		{"studio", "con cada acorde de la guitarra", "guitar-standing"},
		{"room", "en mi cama pienso en ti", "sleep"},
		{"room", "cierro la puerta y me voy", "open-door"},
		{"room", "un libro abierto", "read"},
		{"street", "walking under my umbrella", "walk"},
		{"street", "dancing with my umbrella", "dance-1"},
		{"street", "under the umbrella", "walk-slow"},
		{"street", "the piano in my heart", ""}, // a street takes no piano
		{"field", "my bed is the grass", ""},
		{"room", "cada nota es un recuerdo", ""}, // a memory is not somebody remembering
		{"room", "recuerdo aquella tarde", "think"},
	} {
		if got := verseDoes(c.set, plainWords(c.line)); got != c.does {
			t.Errorf("%s: %q: %q, not %q", c.set, c.line, got, c.does)
		}
	}
}

// A song with nothing to ask: the figure does something of each set, never the same twice in a row, the introduction and the end too, and it
// only dances where there is rhythm.
func TestWithNothingAskedTheFigureUsesTheSet(t *testing.T) {
	for _, set := range Sets {
		scenes := sungScenes("", "la la la", "la la la", "la la la", "la la la", "la la la", "la la la", "")
		for i := range scenes {
			scenes[i].Section = "Verse"
		}
		raw, err := json.Marshal(map[string]any{"story": "s", "place": "p", "thread": "note", "scenes": []any{}, "places": []Place{{"verse", set, "night"}}})
		if err != nil {
			t.Fatal(err)
		}
		p, _, err := MakePlan(context.Background(), PlanInput{Look: Miniature, Scenes: scenes, BPM: 80}, stubAsker(raw))
		if err != nil {
			t.Fatal(err)
		}
		whoWhatWhere(t, p)
		seen := map[string]bool{}
		for i, s := range p.Scenes {
			if s.Set != set {
				t.Fatalf("scene %d is in the %s, not the %s", i+1, s.Set, set)
			}
			if family(s.Does) == "dance" || looking(s.Does) {
				t.Errorf("%s: scene %d: %q with no rhythm and nothing to look for", set, i+1, s.Does)
			}
			seen[s.Does] = true
		}
		if len(seen) < 3 {
			t.Errorf("%s: only %v", set, seen)
		}
	}
}
