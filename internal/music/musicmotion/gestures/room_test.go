package gestures

// What travels is put in the room of a set without its feet skating (design D6).

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

func span(m []skeleton.Pose) (wide, deep float64) {
	lo, hi := m[0].P[skeleton.Hips], m[0].P[skeleton.Hips]
	for _, p := range m {
		for _, a := range []int{0, 2} {
			lo[a], hi[a] = math.Min(lo[a], p.P[skeleton.Hips][a]), math.Max(hi[a], p.P[skeleton.Hips][a])
		}
	}
	return hi[0] - lo[0], hi[2] - lo[2]
}

// encoded is a take of the motion after it is made to go so many times as far, its feet on the floor: what walks far.
func encoded(t *testing.T, name string, far float64) []skeleton.Pose {
	t.Helper()
	take, _, err := Fit(house(t, name))
	if err != nil {
		t.Fatal(err)
	}
	m, err := skeleton.Decode(take.Data)
	if err != nil {
		t.Fatal(err)
	}
	if far != 1 {
		for f := range m {
			root := m[f].P[skeleton.Hips]
			m[f].Place(skeleton.Vec{root[0] * far, root[1], root[2] * far})
		}
		skeleton.Ground(m, skeleton.FPS)
	}
	return m
}

// scaled is the path of the hips alone made shorter, the legs as they were: what a set did before the feet were put down anew.
func scaled(m []skeleton.Pose) []skeleton.Pose {
	wide, deep := span(m)
	k := math.Min(1, math.Min(skeleton.RoomWide/wide, skeleton.RoomDeep/deep))
	out := append([]skeleton.Pose(nil), m...)
	for f := range out {
		root := out[f].P[skeleton.Hips]
		out[f].Place(skeleton.Vec{root[0] * k, root[1], root[2] * k})
	}
	return out
}

func under(m []skeleton.Pose) float64 {
	deep := 0.0
	for _, p := range m {
		for _, leg := range skeleton.Legs {
			_, at := skeleton.Lowest(p, leg)
			deep = math.Max(deep, -at[1])
		}
	}
	return deep * 1000
}

func TestWhatTravelsIsShortenedWithItsStepsOrCrosses(t *testing.T) {
	m := encoded(t, "walk", 1)
	wide, deep := span(m)
	if wide <= skeleton.RoomWide && deep <= skeleton.RoomDeep {
		t.Fatalf("the walk of the house goes %.1f by %.1f m: it does not try the shortening", wide, deep)
	}
	for _, c := range []struct {
		far     float64
		crosses bool
	}{{.6, false}, {1, true}, {6, true}} {
		m := encoded(t, "walk", c.far)
		before := skeleton.Skate(m, m, skeleton.FPS)
		out, crosses := skeleton.Room(m, skeleton.FPS)
		wide, deep := span(m)
		w, d := span(out)
		t.Logf("%.1f times: %.1f by %.1f m into %.1f by %.1f, crosses %v; the feet go %.0f mm, %.0f as made and %.0f with the hips alone shortened",
			c.far, wide, deep, w, d, crosses, skeleton.Skate(m, out, skeleton.FPS), before, skeleton.Skate(m, scaled(m), skeleton.FPS))
		if crosses != c.crosses || len(out) != len(m) {
			t.Errorf("%.1f times: crosses %v, %d moments of %d", c.far, crosses, len(out), len(m))
		}
		if skate := skeleton.Skate(m, out, skeleton.FPS); skate > before+15 {
			t.Errorf("%.1f times: the feet go %.0f mm under their weight, %.0f before", c.far, skate, before)
		}
		most := skeleton.RoomWide
		if crosses { // across the set, unless that would be less than half of it
			most = math.Max(skeleton.CrossWide, math.Hypot(wide, deep)/2+.3)
		} else if w < wide*.49 || d < deep*.49 {
			t.Errorf("%.1f times: shortened to less than half: %.1f by %.1f of %.1f by %.1f", c.far, w, d, wide, deep)
		}
		if w > most+.3 || d > skeleton.RoomDeep+.3 && !crosses {
			t.Errorf("%.1f times: it goes %.1f by %.1f m", c.far, w, d)
		}
		if deep := under(out); deep > 12 {
			t.Errorf("%.1f times: a foot goes %.0f mm under the floor", c.far, deep)
		}
	}
	// what does not travel is left as it is, about the middle
	still := encoded(t, "wave", 1)
	out, crosses := skeleton.Room(still, skeleton.FPS)
	if crosses || skeleton.Skate(still, out, skeleton.FPS) > skeleton.Skate(still, still, skeleton.FPS)+1 {
		t.Errorf("a wave was moved about: crosses %v", crosses)
	}
}

// The attempts of the trial that travel farther than a set has room for.
func TestTheAttemptsOfTheTrialThatTravel(t *testing.T) {
	dir := os.Getenv("VERITMO_GESTURE_TRIAL")
	if dir == "" {
		t.Skip("set VERITMO_GESTURE_TRIAL")
	}
	n, across := 0, 0
	var worstMade, worstOld, worst float64
	for i := 1; i <= 20; i++ {
		for k := 1; k <= 3; k++ {
			at := filepath.Join(dir, fmt.Sprintf("%02d-%d", i, k))
			motion, err := readMotion(at)
			if err != nil {
				t.Fatal(err)
			}
			take, _, err := Fit(motion)
			if err != nil {
				t.Fatal(at, err)
			}
			m, err := skeleton.Decode(take.Data)
			if err != nil {
				t.Fatal(at, err)
			}
			wide, deep := span(m)
			if wide <= skeleton.RoomWide && deep <= skeleton.RoomDeep {
				continue
			}
			n++
			out, crosses := skeleton.Room(m, skeleton.FPS)
			if crosses {
				across++
			}
			w, d := span(out)
			made, old, now := skeleton.Skate(m, m, skeleton.FPS), skeleton.Skate(m, scaled(m), skeleton.FPS), skeleton.Skate(m, out, skeleton.FPS)
			worstMade, worstOld, worst = math.Max(worstMade, made), math.Max(worstOld, old), math.Max(worst, now)
			t.Logf("%02d-%d %.1f by %.1f -> %.1f by %.1f m, crosses %-5v feet go %4.0f mm as made, %5.0f with the hips alone, %4.0f now; %2.0f mm under",
				i, k, wide, deep, w, d, crosses, made, old, now, under(out))
			if now > made+15 {
				t.Errorf("%02d-%d: the feet go %.0f mm under their weight, %.0f before", i, k, now, made)
			}
		}
	}
	t.Logf("%d travel, %d cross; the worst: %.0f mm as made, %.0f with the hips alone shortened, %.0f now", n, across, worstMade, worstOld, worst)
}
