package gestures

// From a motion to a take of the figure, with nothing chosen by hand (design D4): which way it is seen, where its spot is and whether its end is
// held or swings on are worked out, and what makes an attempt be thrown away is measured.

import (
	"fmt"
	"math"
	"strings"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

// Take is a movement as the figure does it, in the format of looks/figure.json.
type Take struct {
	Yaw   float64 `json:"yaw"`
	Swing *int    `json:"swing,omitempty"`
	Data  string  `json:"data"`
}

// Measures are what the fitting found in a motion.
type Measures struct {
	SlideBefore float64 `json:"slide_before_mm"`
	Slide       float64 `json:"slide_mm"`
	LowestHips  float64 `json:"lowest_hips_m"`
	InTheAir    float64 `json:"in_the_air_s"` // the longest time with nothing of the body on the floor
	Travels     float64 `json:"travels_m"`
	Held        bool    `json:"held"`
}

const (
	// travelling is how far the hips have to go from where they start for the movement to be one that travels.
	travelling = .8
	// mostSlide and mostInTheAir are what an attempt may do before it is thrown away, and down how low the hips are when the body is on the floor.
	mostSlide    = 100.0
	mostInTheAir = 1.0
	down         = .45
)

// floorWords are the words of an understood sentence that ask for the body to go down.
var floorWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields("floor ground kneel kneels kneeling lie lies lying sit sits sitting seated crouch crouches crouching squat squats squatting " +
		"fall falls falling roll rolls rolling crawl crawls crawling breakdance breakdances breakdancing swim swims swimming handstand cartwheel prone " +
		"face-down lay lays laying") {
		floorWords[w] = true
	}
}

// onKnees are the ways of asking for the body to go down that are not one word: "bends their knees" is not one.
var onKnees = []string{"to their knees", "on their knees", "on one knee", "to one knee", "to the knees"}

// Wrong says why an attempt is not good, or "" when it is. understood is what the model was asked, in English: a body on the floor is only wrong
// when nobody asked for it.
func (m Measures) Wrong(understood string) string {
	asked := false
	for _, w := range strings.FieldsFunc(strings.ToLower(understood), func(r rune) bool { return r != '-' && (r < 'a' || r > 'z') }) {
		asked = asked || floorWords[w]
	}
	for _, s := range onKnees {
		asked = asked || strings.Contains(strings.ToLower(understood), s)
	}
	switch {
	case m.Slide > mostSlide:
		return fmt.Sprintf("the feet slide %.0f mm", m.Slide)
	case m.LowestHips < down && !asked:
		return "it falls to the floor"
	case m.InTheAir > mostInTheAir:
		return fmt.Sprintf("it leaves the floor for %.1f s", m.InTheAir)
	}
	return ""
}

// Fit makes the take of a motion.
func Fit(motion Motion) (Take, Measures, error) {
	if err := motion.Check(); err != nil {
		return Take{}, Measures{}, err
	}
	m := motion.poses()
	var out Measures
	way := over(m[len(m)-1].P[skeleton.Hips].Sub(m[0].P[skeleton.Hips]))
	out.Travels = way.Len()

	// seen from three quarters: what travels looks to the side it goes (backwards it still faces us), what stays looks nearly at us as it starts, and
	// never gives its back while it is still at its end
	yaw := 20.0
	from := heading(m[0])
	if out.Travels > travelling {
		yaw, from = 55, meanHeading(m)
		if ahead := math.Atan2(way[0], way[2])*180/math.Pi - from; math.Cos(ahead*math.Pi/180) < 0 {
			yaw = -55 // backwards: facing left, it still goes to the right
		}
	}
	turn(m, yaw-from)
	out.Held = still(m)
	if out.Held && out.Travels <= travelling {
		if end := meanHeading(m[len(m)-15:]); math.Abs(end) > 100 {
			turn(m, 20-end)
		}
	}

	out.SlideBefore, out.Slide = skeleton.Ground(m, MotionFPS)
	lift(m)
	out.LowestHips = math.Inf(1)
	air := 0
	for f := range m {
		out.LowestHips = math.Min(out.LowestHips, m[f].P[skeleton.Hips][1])
		if touches(m[f]) {
			air = 0
		} else {
			air++
		}
		out.InTheAir = math.Max(out.InTheAir, float64(air)/MotionFPS)
	}
	spot(m, 0, len(m)) // the middle of where it goes is the spot of the figure

	half := halved(m)
	t := Take{Yaw: yaw, Data: skeleton.Encode(half)}
	if !out.Held {
		s := max(0, len(half)-3*skeleton.FPS) // the last three seconds go back and forth
		t.Swing = &s
	}
	return t, out, nil
}

// halved are the moments a take keeps: one of every two.
func halved(m []skeleton.Pose) []skeleton.Pose {
	out := make([]skeleton.Pose, 0, (len(m)+1)/2)
	for f := 0; f < len(m); f += MotionFPS / skeleton.FPS {
		out = append(out, m[f])
	}
	return out
}

// over is a point or a way as seen on the floor.
func over(v skeleton.Vec) skeleton.Vec { return skeleton.Vec{v[0], 0, v[2]} }

// spot moves the motion so that the middle of where the hips are between from and to is at the centre.
func spot(m []skeleton.Pose, from, to int) {
	var at skeleton.Vec
	for f := from; f < to; f++ {
		at = at.Add(m[f].P[skeleton.Hips])
	}
	at = over(at.Mul(1 / float64(to-from)))
	for f := range m {
		m[f].Place(m[f].P[0].Sub(at))
	}
}

// turn rotates the whole motion about the vertical.
func turn(m []skeleton.Pose, deg float64) {
	q := skeleton.Yaw(deg)
	for f := range m {
		for j := range skeleton.Joints {
			m[f].G[j] = q.Mul(m[f].G[j])
		}
		m[f].Place(q.Rot(m[f].P[0]))
	}
}

// heading is where the hips look, in degrees from +z.
func heading(p skeleton.Pose) float64 {
	v := p.G[skeleton.Hips].Rot(skeleton.Vec{0, 0, 1})
	return math.Atan2(v[0], v[2]) * 180 / math.Pi
}

// meanHeading is where the hips look on the whole.
func meanHeading(m []skeleton.Pose) float64 {
	var sin, cos float64
	for _, p := range m {
		h := heading(p) * math.Pi / 180
		sin, cos = sin+math.Sin(h), cos+math.Cos(h)
	}
	return math.Atan2(sin, cos) * 180 / math.Pi
}

// still says whether the joints hardly move over the last half second.
func still(m []skeleton.Pose) bool {
	from := max(1, len(m)-15)
	most := 0.0
	for _, j := range []int{skeleton.Hips, skeleton.Head, skeleton.LeftHand, skeleton.RightHand, skeleton.LeftLeg + 2, skeleton.RightLeg + 2} {
		way := 0.0
		for f := from; f < len(m); f++ {
			way += m[f].P[j].Sub(m[f-1].P[j]).Len()
		}
		most = math.Max(most, way*MotionFPS/float64(len(m)-from))
	}
	return most < .22 // metres a second
}

// thickness is how far the wood of the mannequin reaches from a joint that may bear it.
var thickness = map[int]float64{skeleton.Hips: .1, skeleton.Chest: .11, skeleton.Head: .11, skeleton.LeftHand: .03, skeleton.RightHand: .03,
	skeleton.LeftLeg + 1: .05, skeleton.RightLeg + 1: .05}

// lift raises the moments where the body would go into the floor (lying down, kneeling): the floor is found by the feet, which say nothing there.
func lift(m []skeleton.Pose) {
	up := make([]float64, len(m))
	for f := range m {
		for j, r := range thickness {
			up[f] = math.Max(up[f], r-m[f].P[j][1])
		}
	}
	for f, most := range skeleton.Widened(up, 8) {
		m[f].Place(m[f].P[0].Add(skeleton.Vec{0, most, 0}))
	}
}

// touches says whether anything of the body is on the floor: a foot, or what bears it when it kneels or lies.
func touches(p skeleton.Pose) bool {
	const near = .08
	for _, leg := range skeleton.Legs {
		if _, at := skeleton.Lowest(p, leg); at[1] <= near {
			return true
		}
	}
	for j, r := range thickness {
		if p.P[j][1]-r <= near {
			return true
		}
	}
	return false
}
