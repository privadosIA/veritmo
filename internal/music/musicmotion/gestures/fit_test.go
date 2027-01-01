package gestures

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

func read(t *testing.T, root, turns string) Motion {
	t.Helper()
	r, err := os.ReadFile(root)
	if err != nil {
		t.Fatal(err)
	}
	q, err := os.ReadFile(turns)
	if err != nil {
		t.Fatal(err)
	}
	return Motion{Root: Floats(r), Turns: Floats(q)}
}

func house(t *testing.T, name string) Motion {
	return read(t, filepath.Join("testdata", "house", name+".root.f32"), filepath.Join("testdata", "house", name+".rot.f32"))
}

// The takes of the house whose motion is kept come out of this fitting as they are in looks/figure.json, when they are turned and centred as was
// chosen by hand for each.
func TestTheTakesOfTheHouseComeOutAsTheyAre(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "looks", "figure.json"))
	if err != nil {
		t.Fatal(err)
	}
	var there map[string]Take
	if err := json.Unmarshal(raw, &there); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		yaw    float64
		facing func([]skeleton.Pose) float64 // where it looks before it is turned
		at     func([]skeleton.Pose) (int, int)
	}{
		{"walk", 62, func(m []skeleton.Pose) float64 {
			way := m[len(m)-1].P[skeleton.Hips].Sub(m[0].P[skeleton.Hips])
			return math.Atan2(way[0], way[2]) * 180 / math.Pi
		}, func(m []skeleton.Pose) (int, int) { return len(m) - 30, len(m) }},
		{"wave", 0, func(m []skeleton.Pose) float64 { return heading(m[len(m)/3]) }, func(m []skeleton.Pose) (int, int) { return 0, len(m) }},
		{"sit-down", 38, func(m []skeleton.Pose) float64 { return heading(m[len(m)-1]) }, nil},
		{"lie-down", 80, func(m []skeleton.Pose) float64 { return heading(m[len(m)-1]) }, func(m []skeleton.Pose) (int, int) { return 0, len(m) }},
	} {
		motion := house(t, c.name)
		if err := motion.Check(); err != nil {
			t.Fatal(c.name, err)
		}
		m := motion.poses()
		turn(m, c.yaw-c.facing(m))
		skeleton.Ground(m, MotionFPS)
		lift(m)
		if c.at != nil {
			from, to := c.at(m)
			spot(m, from, to)
		} else { // on a chair the spot is where it sits
			var seated []skeleton.Pose
			for _, p := range m {
				if p.P[skeleton.Hips][1] < .72 {
					seated = append(seated, p)
				}
			}
			var at skeleton.Vec
			for _, p := range seated {
				at = at.Add(p.P[skeleton.Hips])
			}
			at = over(at.Mul(1 / float64(len(seated))))
			for f := range m {
				m[f].Place(m[f].P[0].Sub(at))
			}
		}
		got, err := skeleton.Decode(skeleton.Encode(halved(m)))
		if err != nil {
			t.Fatal(c.name, err)
		}
		want, err := skeleton.Decode(there[c.name].Data)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if len(got) != len(want) {
			t.Errorf("%s: %d moments, %d in figure.json", c.name, len(got), len(want))
			continue
		}
		most := 0.0
		for f := range got {
			for j := range skeleton.Joints {
				most = math.Max(most, got[f].P[j].Sub(want[f].P[j]).Len())
			}
		}
		if most > .005 {
			t.Errorf("%s: a joint is %.3f m from where figure.json has it", c.name, most)
		}
	}
}

// What the fitting gives: the feet hold, nothing is under the floor, it is seen as it should and its end is held or swings.
func TestFit(t *testing.T) {
	for _, c := range []struct {
		name    string
		travels bool
		held    bool
		asked   string
	}{
		{"walk", true, false, "a person walks"},
		{"wave", false, true, "a person waves"}, // this one ends still: it is held
		{"sit-down", false, true, "a person sits down on a chair"},
		{"lie-down", false, true, "a person lies down"},
	} {
		take, m, err := Fit(house(t, c.name))
		if err != nil {
			t.Fatal(c.name, err)
		}
		if m.Slide > mostSlide || m.Slide > m.SlideBefore || (m.Travels > travelling) != c.travels || m.Held != c.held || (take.Swing == nil) != c.held {
			t.Errorf("%s: %+v, swing %v", c.name, m, take.Swing)
		}
		if why := m.Wrong(c.asked); why != "" {
			t.Errorf("%s: thrown away: %s", c.name, why)
		}
		poses, err := skeleton.Decode(take.Data)
		if err != nil {
			t.Fatal(c.name, err)
		}
		for f, p := range poses {
			for _, leg := range skeleton.Legs {
				if _, at := skeleton.Lowest(p, leg); at[1] < -.012 {
					t.Errorf("%s: moment %d, a foot %.0f mm under the floor", c.name, f, -at[1]*1000)
					break
				}
			}
		}
	}
}

func TestWrong(t *testing.T) {
	standing := Measures{LowestHips: .9}
	for _, c := range []struct {
		m     Measures
		asked string
		wrong bool
	}{
		{standing, "a person waves", false},
		{Measures{LowestHips: .9, Slide: 140}, "a person boxes", true},
		{Measures{LowestHips: .2}, "a person walks", true},
		{Measures{LowestHips: .2}, "a person kneels on the floor", false},
		{Measures{LowestHips: .2}, "a person swims face down", false},
		{Measures{LowestHips: .4}, "a person drops to their knees and raises both arms", false},
		{Measures{LowestHips: .4}, "a person bends their knees and jumps", true},
		{Measures{LowestHips: .9, InTheAir: 1.4}, "a person jumps", true},
		{Measures{LowestHips: .9, InTheAir: .7}, "a person jumps", false},
	} {
		if why := c.m.Wrong(c.asked); (why != "") != c.wrong {
			t.Errorf("%+v %q: %q", c.m, c.asked, why)
		}
	}
}

func TestAMotionThatIsNoneIsRefused(t *testing.T) {
	good := house(t, "wave")
	for name, spoil := range map[string]func(m *Motion){
		"too short":    func(m *Motion) { m.Root, m.Turns = m.Root[:30], m.Turns[:1200] },
		"wrong joints": func(m *Motion) { m.Turns = m.Turns[:len(m.Turns)-4] },
		"not a number": func(m *Motion) { m.Root[4] = float32(math.NaN()) },
		"far away":     func(m *Motion) { m.Root[3] = 1e6 },
		"no turn":      func(m *Motion) { m.Turns[0], m.Turns[1], m.Turns[2], m.Turns[3] = 0, 0, 0, 0 },
	} {
		m := Motion{Root: append([]float32{}, good.Root...), Turns: append([]float32{}, good.Turns...)}
		spoil(&m)
		if err := m.Check(); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
}
