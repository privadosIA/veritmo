package looks

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/music/songmap"
)

// format is a shape a film is made in, with the frame its pictures are measured in, in units.
type format struct {
	name       string
	tall       bool
	wide, high float64
}

var formats = []format{{"wide", false, Width, Height}, {"vertical", true, Height, Width}}

// staged builds a film of scenes each in a set, one line each; it is wide unless told it is vertical.
func staged(t *testing.T, look string, scenes []PlanScene, codes []string, tall ...bool) (Song, []Shown) {
	t.Helper()
	var plan Plan
	for i, s := range scenes {
		s.FilmScene = FilmScene{Start: float64(i * 4), End: float64(i*4 + 4), Lines: []Line{{Words: wordsOf("una luz en la casa", float64(i*4)+0.2)}}}
		plan.Scenes = append(plan.Scenes, s)
	}
	song := SongOf(plan, float64(len(scenes)*4), 100, nil)
	song.Vertical = len(tall) > 0 && tall[0]
	history, err := History(context.Background(), browserPath(t), look, song, codes)
	if err != nil {
		t.Fatal(err)
	}
	return song, history
}

// Every set is drawn in every light, in both looks, with no warning.
func TestEverySetInEveryLight(t *testing.T) {
	for _, f := range formats {
		for look := range Kits {
			var scenes []PlanScene
			var codes []string
			for i, set := range Sets {
				for k := range Lights {
					scenes = append(scenes, PlanScene{Set: set, Light: Lights[(i+k)%len(Lights)]})
					codes = append(codes, "look.shot({name:'"+[]string{"orbit", "low"}[len(codes)%2]+"'});look.shape({name:'figure', does:'wait'});look.shape({name:'key'});look.words(scene.lines[0], {});")
				}
			}
			song, history := staged(t, look, scenes, codes, f.tall)
			for i := 0; i < len(scenes); i += 3 {
				p, err := ScenePage(look, song, codes, i, history)
				if err != nil {
					t.Fatal(err)
				}
				s := session(t, p)
				frame(t, s, 2)
				if w := warnings(t, s); len(w) > 0 || len(s.Problems()) > 0 {
					t.Errorf("%s %s: %s in %s: %v %v", f.name, look, scenes[i].Set, scenes[i].Light, w, s.Problems())
				}
				s.Close()
			}
		}
	}
}

// Whatever it does and however the camera sees it, the figure is in the picture while the line is sung.
func TestTheFigureNeverLeavesTheFrame(t *testing.T) {
	for _, f := range formats {
		for look := range Kits {
			var scenes []PlanScene
			var codes []string
			for i, does := range Does() {
				scenes = append(scenes, PlanScene{Set: Sets[(i/3)%len(Sets)], Light: "day"})
				codes = append(codes, fmt.Sprintf("look.shot({name:'%s'});look.shape({name:'figure', does:'%s'});look.words(scene.lines[0], {});", []string{"close", "travelling", "low", "reveal", "orbit", "overhead", "crossing", "pair"}[i%8], does))
			}
			song, history := staged(t, look, scenes, codes, f.tall)
			for i, does := range Does() {
				p, err := ScenePage(look, song, codes, i, history)
				if err != nil {
					t.Fatal(err)
				}
				s := session(t, p)
				for _, at := range []float64{0.05, 0.3, 0.8, 1.6, 3.0, 3.8} {
					frame(t, s, at)
					var points [][2]float64
					if err := s.EvalJSON(context.Background(), "JSON.stringify(window.__figure())", &points); err != nil {
						t.Fatal(err)
					}
					if len(points) == 0 {
						t.Errorf("%s %s: %s: no figure", f.name, look, does)
						break
					}
					for _, q := range points {
						// while the camera is on its way from the scene before, the middle of the figure (its hips) is in the picture; then all of it
						if len(points) > 1 && (points[1][0] < 0 || points[1][0] > f.wide) {
							t.Errorf("%s %s: %s in %s at %.1f s: the figure is out of the picture, at %.0f", f.name, look, does, scenes[i].Set, at, points[1][0])
						}
						if at > 1.5 && (q[0] < 0 || q[0] > f.wide || q[1] < 0 || q[1] > f.high) {
							t.Errorf("%s %s: %s in %s at %.1f s: a part of the figure is at %.0f,%.0f", f.name, look, does, scenes[i].Set, at, q[0], q[1])
							break
						}
					}
				}
				s.Close()
			}
		}
	}
}

// A scene that begins with the figure far from where the one before left the camera does not show an empty set while the camera goes there.
func TestTheCameraOnItsWayKeepsTheFigure(t *testing.T) {
	for _, f := range formats {
		for look := range Kits {
			codes := []string{
				"look.shot({name:'close'});look.shape({name:'figure', does:'look-around'});",
				"look.shot({name:'travelling'});look.shape({name:'figure', does:'walk-happy'});",
			}
			song, history := staged(t, look, []PlanScene{{Set: "street", Light: "dawn"}, {Set: "street", Light: "dawn"}}, codes, f.tall)
			p, err := ScenePage(look, song, codes, 1, history)
			if err != nil {
				t.Fatal(err)
			}
			s := session(t, p)
			for _, at := range []float64{0.05, 0.2, 0.45, 0.85, 1.35} {
				frame(t, s, at)
				if points := read[[][2]float64](t, s, "window.__figure()"); len(points) < 2 || points[1][0] < 0 || points[1][0] > f.wide {
					t.Errorf("%s %s: at %.2f s the figure is out of the picture: %v", f.name, look, at, points)
				}
			}
		}
	}
}

// What the set has and the scene brings, the figure uses, and there is one of it.
func TestTheFigureUsesWhatThereIs(t *testing.T) {
	for look := range Kits {
		codes := []string{
			"look.shot({name:'orbit'});look.shape({name:'figure', does:'wait'});look.shape({name:'piano'});",
			"look.shot({name:'low'});look.shape({name:'figure', does:'wave'});look.shape({name:'bed'});",
		}
		song, history := staged(t, look, []PlanScene{{Set: "studio", Light: "day"}, {Set: "field", Light: "day"}}, codes)
		for i := range codes {
			p, err := ScenePage(look, song, codes, i, history)
			if err != nil {
				t.Fatal(err)
			}
			s := session(t, p)
			frame(t, s, 2)
			var names []string
			for _, piece := range read[shown](t, s, "window.__pieces()").Pieces {
				names = append(names, piece.Name)
			}
			if !slices.Equal(names, []string{Figure}) {
				t.Errorf("%s: scene %d shows %v: what the figure uses is drawn with it", look, i+1, names)
			}
			s.Close()
		}
	}
}

// The plan gives the song two to four places, the verse in one and the chorus in another, each part always in its own, and tells what is not sung.
func TestTheSongHasItsPlaces(t *testing.T) {
	m := aSong()
	for i := range m.Words {
		m.Words[i].Heard = m.Words[i].Line != 1 // one line is not heard where it is written
	}
	unsung := Unsung(m)
	if len(unsung) != 1 || !strings.Contains(unsung[0], "neon") {
		t.Fatalf("unsung: %q", unsung)
	}
	plan, _, err := MakePlan(context.Background(), PlanInput{Look: Miniature, Scenes: FilmScenes(m), Unsung: unsung}, nil)
	if err != nil {
		t.Fatal(err)
	}
	byPart, sets := map[string]string{}, map[string]bool{}
	for i, s := range plan.Scenes {
		if strings.Contains(s.Text(), "neon") {
			t.Errorf("scene %d sings a line nobody sings", i+1)
		}
		if !slices.Contains(Sets, s.Set) || !slices.Contains(Lights, s.Light) {
			t.Fatalf("scene %d is in %q, %q", i+1, s.Set, s.Light)
		}
		sets[s.Set] = true
		part := partOf(s.Section)
		if byPart[part] != "" && byPart[part] != s.Set+" "+s.Light {
			t.Errorf("the %s is in two places", part)
		}
		byPart[part] = s.Set + " " + s.Light
	}
	if len(sets) < 2 || len(sets) > 4 || byPart["verse"] == byPart["chorus"] || len(plan.Unsung) != 1 {
		t.Errorf("places %v, unsung %v", byPart, plan.Unsung)
	}
	raw, _ := json.Marshal(plan.Places)
	if len(plan.Places) == 0 {
		t.Errorf("no places: %s", raw)
	}
	nobody := songmap.Map{Words: []songmap.Word{{Text: "la", Line: 0, End: 1}}}
	if len(Unsung(nobody)) != 0 {
		t.Error("with a song nobody listened to, every line is taken as sung")
	}
}

// Under a roof, what belongs outdoors is a little model: no whole house or tree in a bedroom.
func TestOutdoorThingsAreModelsIndoors(t *testing.T) {
	for look := range Kits {
		codes := []string{"look.shot({name:'orbit'});look.shape({name:'house'});look.shape({name:'tree'});look.shape({name:'key'});"}
		song, history := staged(t, look, []PlanScene{{Set: "room", Light: "night"}}, codes)
		p, err := ScenePage(look, song, codes, 0, history)
		if err != nil {
			t.Fatal(err)
		}
		s := session(t, p)
		frame(t, s, 2)
		var heights []float64
		if err := s.EvalJSON(context.Background(), `JSON.stringify(Looks.sets.stage({set:'room', light:'day', main:'house', run:0, pieces:[{name:'house', o:{}}, {name:'tree', o:{}}]}).places.map(function (p) { return p.m; }))`, &heights); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(heights, []float64{0.55, 0.55}) {
			t.Errorf("%s: a house and a tree indoors are %v tall", look, heights)
		}
		// and on the toy table everything that is larger than a person is a toy, the sky too
		if err := s.EvalJSON(context.Background(), `JSON.stringify(Looks.sets.stage({set:'table', light:'day', main:'train', run:0, pieces:[{name:'train', o:{}}, {name:'house', o:{}}, {name:'sun', o:{}}, {name:'plane', o:{}}]}).places.map(function (p) { return p.m; }))`, &heights); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(heights, []float64{0.85, 0.85, 0.85, 0.85}) {
			t.Errorf("%s: a train, a house, a sun and a plane on the toy table are %v tall", look, heights)
		}
		s.Close()
	}
}

// A piano the scene brings is played sideways on: seen from behind it would hide who plays.
func TestWhoPlaysIsNotHiddenByThePiano(t *testing.T) {
	codes := []string{"look.shot({name:'orbit'});look.shape({name:'figure', does:'piano', faces:'front'});"}
	song, history := staged(t, Miniature, []PlanScene{{Set: "room", Light: "night"}}, codes)
	p, err := ScenePage(Miniature, song, codes, 0, history)
	if err != nil {
		t.Fatal(err)
	}
	s := session(t, p)
	var yaw float64
	if err := s.EvalJSON(context.Background(), `JSON.stringify(Looks.sets.stage({set:'room', light:'day', run:0, pieces:[{name:'figure', o:{does:'piano'}}]}).figure.o.anchor.yaw)`, &yaw); err != nil {
		t.Fatal(err)
	}
	if yaw != -68 {
		t.Errorf("the piano in a room is turned %v degrees", yaw)
	}
}

// Nothing of the set nor of the scene passes between who looks and the figure, whatever it does and however the camera sees it.
func TestNothingCoversTheFigure(t *testing.T) {
	// what a verse may bring beside the figure, and the movements that take it near the set's own things
	brought := []string{"flower", "mirror", "door", "lantern", "frame", "clock", "tree", "heart", "house", "candle", "umbrella", "globe"}
	does := []string{"write", "walk-slow", "wait", "dance-2", "sing", "piano"}
	shots := []string{"close", "travelling", "low", "reveal", "orbit", "overhead", "crossing", "pair"}
	for _, f := range formats {
		for look := range Kits {
			var scenes []PlanScene
			var codes []string
			for i, set := range Sets {
				for k := range len(does) {
					n := i*len(does) + k
					scenes = append(scenes, PlanScene{Set: set, Light: Lights[n%len(Lights)]})
					codes = append(codes, fmt.Sprintf("look.shot({name:'%s'});look.shape({name:'figure', does:'%s'});look.shape({name:'%s'});look.shape({name:'%s'});look.words(scene.lines[0], {});",
						shots[n%len(shots)], does[k], brought[n%len(brought)], brought[(n+5)%len(brought)]))
				}
			}
			song, history := staged(t, look, scenes, codes, f.tall)
			for i := range scenes {
				p, err := ScenePage(look, song, codes, i, history)
				if err != nil {
					t.Fatal(err)
				}
				s := session(t, p)
				for _, at := range []float64{0, 0.4, 1.1, 1.9, 2.6, 3.3, 3.95} {
					frame(t, s, at)
					if over := read[[]string](t, s, "window.__covering()"); len(over) > 0 {
						t.Errorf("%s %s: scene %d (%s) at %.2f s: %v between the camera and the figure", f.name, look, i, scenes[i].Set, at, over)
						break
					}
				}
				s.Close()
			}
		}
	}
}
