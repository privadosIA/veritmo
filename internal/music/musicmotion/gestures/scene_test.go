package gestures

// A written movement in a scene (design D6): the figure stays in the picture, nothing covers it and what travels is shortened.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/music/musicmotion/looks/skeleton"
	"veritmo/internal/video/motion"
)

// long is how long the scene of the movement lasts in these films, in seconds.
const long = 5.0

var shots = []string{"close", "travelling", "low", "reveal", "orbit", "overhead", "crossing", "pair"}

// inScene draws the second scene of a film of two in one set, so that the camera comes from the one before, with the figure doing the movement;
// it says where the figure leaves the picture or is covered, and returns how much of the picture it takes at its largest. The film is wide or
// vertical.
func inScene(t *testing.T, browser, look string, move looks.Move, k int, name string, tall bool) float64 {
	t.Helper()
	does := looks.MinePrefix + fmt.Sprintf("%012x", k+1)
	set := looks.Sets[k%len(looks.Sets)]
	plan := looks.Plan{Look: look, Moves: map[string]looks.Move{does: move}}
	codes := []string{
		"look.shot({name:'close'});look.shape({name:'figure', does:'wait'});look.words(scene.lines[0], {});",
		fmt.Sprintf("look.shot({name:'%s'});look.shape({name:'figure', does:'%s'});look.words(scene.lines[0], {});", shots[k%len(shots)], does),
	}
	for i := range codes {
		from := float64(i) * long
		var words []looks.Word
		for w, text := range strings.Fields("una luz en la casa") {
			words = append(words, looks.Word{Text: text, Start: from + 0.2 + 0.4*float64(w), End: from + 0.5 + 0.4*float64(w)})
		}
		plan.Scenes = append(plan.Scenes, looks.PlanScene{Set: set, Light: "day",
			FilmScene: looks.FilmScene{Start: from, End: from + long, Lines: []looks.Line{{Words: words}}}})
	}
	song := looks.SongOf(plan, 2*long, 100, nil)
	song.Vertical = tall
	wide, high := float64(looks.Width), float64(looks.Height)
	if tall {
		wide, high, name = high, wide, name+" vertical"
	}
	page, err := looks.ScenePage(look, song, codes, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := motion.Open(context.Background(), browser, page, motion.Limits{Frame: 2 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	frame := func(at float64) []byte {
		png, err := s.Frame(context.Background(), at)
		if err != nil {
			t.Fatal(err)
		}
		return png
	}
	read := func(of string, into any) {
		if err := s.EvalJSON(context.Background(), "JSON.stringify("+of+")", into); err != nil {
			t.Fatal(err, s.Problems())
		}
	}
	var hidden struct {
		asked, lost, other, worst int
		at                        float64
		by                        map[string]int
	}
	defer func() {
		if hidden.worst > headSlack {
			t.Errorf("%s: %s: the head is lost under what is behind it at %d of %d points; the worst at %.2f s: %d of 72, under %v", look, name, hidden.lost, hidden.asked, hidden.at, hidden.worst, hidden.by)
		} else if hidden.lost > 0 {
			t.Logf("%s: %s: %d of %d points of the head's line are under the edge of a part behind it", look, name, hidden.lost, hidden.asked)
		}
		if hidden.other > 0 {
			t.Logf("%s: %s: %d of %d points of the head are under what is not the figure (words, the set)", look, name, hidden.other, hidden.asked)
		}
	}()
	largest := 0.0
	middles := [2]float64{1, 0} // the least and the most to a side the middle of the figure is in the picture
	for at := 0.05; at < long; at += 0.25 {
		frame(at)
		if look == looks.Diagram {
			h := seeHead(t, s)
			if h.Asked == 0 {
				t.Errorf("%s: %s at %.2f s: no head was found", look, name, at)
			}
			hidden.asked, hidden.lost, hidden.other = hidden.asked+h.Asked, hidden.lost+h.Lost, hidden.other+h.Other
			if h.Lost > hidden.worst {
				hidden.worst, hidden.at, hidden.by = h.Lost, at, h.By
			}
		}
		var points [][2]float64
		read("window.__figure()", &points)
		if len(points) == 0 {
			t.Errorf("%s: %s: no figure", look, name)
			return 0
		}
		lo, hi := [2]float64{1e9, 1e9}, [2]float64{-1e9, -1e9}
		for _, q := range points {
			for a := range 2 {
				lo[a], hi[a] = math.Min(lo[a], q[a]), math.Max(hi[a], q[a])
			}
		}
		middle := (lo[0] + hi[0]) / 2 / wide
		middles = [2]float64{math.Min(middles[0], middle), math.Max(middles[1], middle)}
		if lo[0] < 0 || hi[0] > wide || lo[1] < 0 || hi[1] > high {
			t.Errorf("%s: %s in %s, shot %s, at %.2f s: the figure leaves the picture: %.0f,%.0f to %.0f,%.0f", look, name, set, shots[k%len(shots)], at, lo[0], lo[1], hi[0], hi[1])
			return 0
		}
		largest = max(largest, (hi[1]-lo[1])/high, (hi[0]-lo[0])/wide)
	}
	for _, at := range []float64{0.6, long / 2, long - 0.3} {
		frame(at)
		var over []string
		if read("window.__covering()", &over); len(over) > 0 {
			t.Errorf("%s: %s in %s at %.1f s: %v cover the figure", look, name, set, at, over)
		}
	}
	// how far the hips are followed over the floor: what travels was shortened, or crosses the set with the camera going with it
	var went struct {
		At      [2][2]float64 `json:"at"`
		Crosses bool          `json:"crosses"`
	}
	read(fmt.Sprintf("(function(){var f=window.Looks.figure.make({does:'%s'});return {at:[f.follow(0),f.follow(%f)],crosses:f.crosses}})()", does, long), &went)
	most := math.Hypot(skeleton.RoomWide, skeleton.RoomDeep) + .1
	if went.Crosses {
		most = 8 // across the set, and more only for what would be less than half of itself
		if middles[0] < .25 || middles[1] > .75 {
			t.Errorf("%s: %s crosses and the camera does not go with it: the middle of the figure from %.2f to %.2f of the picture", look, name, middles[0], middles[1])
		}
	}
	if far := math.Hypot(went.At[1][0]-went.At[0][0], went.At[1][1]-went.At[0][1]); far > most {
		t.Errorf("%s: %s goes %.1f m over the floor", look, name, far)
	}
	if dir := os.Getenv("VERITMO_GESTURE_FRAMES"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, look+"-"+name+".png"), frame(long*0.6), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var warned []string
	// a shot that takes two things is taken for another, and said
	if read("window.__warnings", &warned); slices.ContainsFunc(warned, func(w string) bool { return !strings.Contains(w, "needs two pieces") }) {
		t.Errorf("%s: %s: %v", look, name, warned)
	}
	return largest
}

func browser(t *testing.T) string {
	t.Helper()
	b, err := motion.Find("")
	if err != nil {
		t.Skip(err)
	}
	return b.Path
}

func TestAMovementThatTravelsAndOneOnTheFloorStayInThePicture(t *testing.T) {
	chrome := browser(t)
	walk := house(t, "walk")
	far := Motion{Root: slices.Clone(walk.Root), Turns: walk.Turns}
	for f := range far.Frames() {
		far.Root[3*f] += 7 * float32(f) / float32(far.Frames()-1) // seven metres to a side
	}
	for k, m := range []Motion{far, house(t, "lie-down")} {
		take, _, err := Fit(m)
		if err != nil {
			t.Fatal(err)
		}
		for _, look := range []string{looks.Miniature, looks.Diagram} {
			for _, tall := range []bool{false, true} {
				if size := inScene(t, chrome, look, Movement{Take: take}.Move(), k*3, fmt.Sprint(k), tall); size < 0.2 {
					t.Errorf("%s, vertical %v: %d: the figure takes %.2f of the picture", look, tall, k, size)
				}
			}
		}
	}
}

// The sixty attempts of a run of trials/gestures, each in a scene of both looks and both formats: none leaves the picture.
func TestTheAttemptsOfTheTrialInAScene(t *testing.T) {
	dir := os.Getenv("VERITMO_GESTURE_TRIAL")
	if dir == "" {
		t.Skip("set VERITMO_GESTURE_TRIAL")
	}
	chrome := browser(t)
	attempts, err := filepath.Glob(filepath.Join(dir, "*-*", "root_positions.f32"))
	if err != nil || len(attempts) == 0 {
		t.Fatal("no attempts", err)
	}
	var sizes []string
	for k, file := range attempts {
		name := filepath.Base(filepath.Dir(file))
		m, err := readMotion(filepath.Dir(file))
		if err != nil {
			t.Fatal(err)
		}
		take, _, err := Fit(m)
		if err != nil {
			t.Fatal(err)
		}
		for _, look := range []string{looks.Miniature, looks.Diagram} {
			// VERITMO_GESTURE_FORMAT names one format alone, wide or vertical
			for format, tall := range map[string]bool{"wide": false, "vertical": true} {
				if only := os.Getenv("VERITMO_GESTURE_FORMAT"); only != "" && only != format {
					continue
				}
				sizes = append(sizes, fmt.Sprintf("%.2f %s %s %s", inScene(t, chrome, look, Movement{Take: take}.Move(), k, name, tall), format, look, name))
			}
		}
	}
	slices.Sort(sizes)
	raw, _ := json.Marshal(sizes[:min(8, len(sizes))])
	t.Logf("%d scenes; of the picture the figure takes, at least %s and in the middle of them %s", len(sizes), raw, sizes[len(sizes)/2])
}
