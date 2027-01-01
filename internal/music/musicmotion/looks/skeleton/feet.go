package skeleton

// The feet on the floor: the floor is found, a foot that bears weight is held where it came down, and nothing goes under. Moments may come at any
// rate: fps says how many a second, and what is told in moments is told for 30.

import (
	"math"
	"slices"
)

// sole is the heel, the ball and the tip of a foot, each in the frame of the bone it hangs from (the foot, at the ankle, or the toes).
var sole = []struct {
	bone int // from the first joint of the leg: 2 the foot, 3 the toes
	at   Vec
}{{2, Vec{0, -.052, -.045}}, {3, Vec{0, -.004, 0}}, {3, Vec{0, -.004, .058}}}

// Legs are the first joint of each leg.
var Legs = [2]int{LeftLeg, RightLeg}

func solePoint(p Pose, leg, i int) Vec {
	s := sole[i]
	return p.P[leg+s.bone].Add(p.G[leg+s.bone].Rot(s.at))
}

// Lowest is the point of the sole of a foot that is nearest the floor, and which of them it is.
func Lowest(p Pose, leg int) (int, Vec) {
	best, at := 0, solePoint(p, leg, 0)
	for i := 1; i < len(sole); i++ {
		if v := solePoint(p, leg, i); v[1] < at[1] {
			best, at = i, v
		}
	}
	return best, at
}

// bearing says which moments a foot bears weight: it is near the floor and hardly moves. It is judged on the motion as it came.
func bearing(m []Pose, leg, fps int) []bool {
	on := make([]bool, len(m))
	was := false
	for f := range m {
		i, at := Lowest(m[f], leg)
		g := max(f-1, 0)
		h := min(f+1, len(m)-1)
		d := solePoint(m[h], leg, i).Sub(solePoint(m[g], leg, i))
		speed := math.Hypot(d[0], d[2]) * float64(fps) / math.Max(1, float64(h-g))
		if was {
			was = at[1] < .06 && speed < .55
		} else {
			was = at[1] < .035 && speed < .3
		}
		on[f] = was
	}
	// no blinks: a hole of two moments is filled, a touch of two moments is none
	hole := moments(2, fps)
	for f := 1; f < len(on)-hole; f++ {
		if on[f-1] && !on[f] && slices.Contains(on[f+1:f+1+hole], true) {
			on[f] = true
		}
	}
	for f := 0; f < len(on); {
		g := f
		for g < len(on) && on[g] == on[f] {
			g++
		}
		if on[f] && g-f < max(2, moments(3, fps)) {
			for k := f; k < g; k++ {
				on[k] = false
			}
		}
		f = g
	}
	return on
}

// slide is how far, in millimetres, the feet go while they bear weight, summed.
func slide(m []Pose, on [2][]bool) float64 {
	out := 0.0
	for f := 1; f < len(m); f++ {
		for k, leg := range Legs {
			if i, at := Lowest(m[f], leg); on[k][f] && on[k][f-1] {
				d := at.Sub(solePoint(m[f-1], leg, i))
				out += math.Hypot(d[0], d[2]) * 1000
			}
		}
	}
	return out
}

// moments is so many moments of 30 a second, at another rate.
func moments(n, fps int) int { return max(1, (n*fps+15)/30) }

// Ground puts the floor of the motion at 0 and holds the feet that bear weight. It gives how far they slid, in millimetres, before and after.
func Ground(m []Pose, fps int) (before, after float64) {
	heights := []float64{}
	for f := range m {
		_, a := Lowest(m[f], LeftLeg)
		_, b := Lowest(m[f], RightLeg)
		heights = append(heights, math.Min(a[1], b[1]))
	}
	slices.Sort(heights)
	floor := heights[len(heights)*3/10] // most of the time a foot is down: this is the floor, not a jump
	for f := range m {
		m[f].Place(m[f].P[0].Sub(Vec{0, floor, 0}))
	}
	on := [2][]bool{bearing(m, LeftLeg, fps), bearing(m, RightLeg, fps)}
	before = slide(m, on)
	lock(m, on, fps)
	return before, slide(m, on)
}

// lock holds each foot where it came down while it bears weight.
func lock(m []Pose, on [2][]bool, fps int) {
	var want [2][]Vec // what each ankle is moved by
	for k, leg := range Legs {
		want[k] = hold(m, leg, on[k], fps)
	}
	legsTo(m, want, fps)
}

// legsTo moves each ankle by what is wanted of it and places the legs again, the feet turned as they were.
func legsTo(m []Pose, want [2][]Vec, fps int) {
	// where a leg is too short for where its foot must be, the hips come down, smoothly
	drop := make([]float64, len(m))
	for f := range m {
		for k, leg := range Legs {
			hip, to := m[f].P[leg], m[f].P[leg+2].Add(want[k][f])
			long := m[f].P[leg+1].Sub(hip).Len() + m[f].P[leg+2].Sub(m[f].P[leg+1]).Len() - .002
			flat := math.Hypot(to[0]-hip[0], to[2]-hip[2])
			if to.Sub(hip).Len() > long && flat < long {
				drop[f] = math.Max(drop[f], (hip[1]-to[1])-math.Sqrt(long*long-flat*flat))
			}
		}
	}
	soft := Widened(drop, moments(6, fps))
	for f := range m {
		root := m[f].P[0].Sub(Vec{0, soft[f], 0})
		m[f].Place(root)
		for k, leg := range Legs {
			to := m[f].P[leg+2].Add(want[k][f]).Add(Vec{0, soft[f], 0})
			// the knee keeps pointing where it pointed; a straight leg bends forward
			mid := m[f].P[leg].Add(m[f].P[leg+2]).Mul(.5)
			pole := m[f].P[leg+1].Sub(mid).Add(m[f].G[leg].Rot(Vec{0, 0, .03}))
			foot, toes := m[f].G[leg+2], m[f].G[leg+3]
			reach(&m[f], leg, to, pole)
			m[f].G[leg+2], m[f].G[leg+3] = foot, toes
			m[f].Place(root)
		}
	}
}

// hold is what the ankle of a leg is moved by at each moment so that it stays where it came down while it bears weight.
func hold(m []Pose, leg int, on []bool, fps int) []Vec {
	want := make([]Vec, len(m))
	held := make([]bool, len(m))
	point, lock := -1, Vec{}
	for f := range m {
		if !on[f] {
			point = -1
			continue
		}
		i, at := Lowest(m[f], leg)
		switch {
		case point < 0:
			point, lock = i, at
			if f > 0 && held[f-1] {
				lock = at.Add(want[f-1])
			}
		case i != point && at[1] < solePoint(m[f], leg, point)[1]: // it rolls from the heel to the toes
			lock = at.Add(want[f-1])
			point = i
		}
		now := solePoint(m[f], leg, point)
		want[f] = Vec{lock[0] - now[0], -at[1], lock[2] - now[2]}
		held[f] = true
	}
	// between two holds the correction goes from one to the other, and fades where there is none near
	ease := moments(7, fps)
	for f := range m {
		if held[f] {
			continue
		}
		a, b := f-1, f+1
		for a >= 0 && !held[a] {
			a--
		}
		for b < len(m) && !held[b] {
			b++
		}
		var v Vec
		if a >= 0 && f-a < ease {
			v = want[a].Mul(smooth(1 - float64(f-a)/float64(ease)))
		}
		if b < len(m) && b-f < ease {
			v = v.Add(want[b].Mul(smooth(1 - float64(b-f)/float64(ease))))
		}
		if a >= 0 && b < len(m) && b-a < ease*2 {
			u := smooth(float64(f-a) / float64(b-a))
			v = want[a].Mul(1 - u).Add(want[b].Mul(u))
		}
		_, at := Lowest(m[f], leg)
		v[1] = math.Max(v[1], -at[1]) // never under the floor
		want[f] = v
	}
	return want
}

// Widened spreads each value over its neighbours, fading to none at reach+1 moments.
func Widened(v []float64, reach int) []float64 {
	out := make([]float64, len(v))
	for f := range v {
		for g := max(0, f-reach); g <= min(len(v)-1, f+reach); g++ {
			out[f] = math.Max(out[f], v[g]*smooth(1-math.Abs(float64(g-f))/float64(reach+1)))
		}
	}
	return out
}

func smooth(u float64) float64 {
	u = math.Min(math.Max(u, 0), 1)
	return u * u * (3 - 2*u)
}

// reach bends a limb of two bones (at joints a and a+1) so that the joint a+2 comes to the target, the knee or elbow towards the pole. It does
// not move the joints: the caller places the pose again.
func reach(p *Pose, a int, target, pole Vec) {
	s, m, e := p.P[a], p.P[a+1], p.P[a+2]
	up, low := m.Sub(s).Len(), e.Sub(m).Len()
	to := target.Sub(s)
	d := math.Min(math.Max(to.Len(), math.Abs(up-low)+1e-4), up+low-1e-4)
	dir := to.Unit()
	side := pole.Sub(dir.Mul(pole.Dot(dir))).Unit()
	cos := (up*up + d*d - low*low) / (2 * up * d)
	mid := s.Add(dir.Mul(up * cos)).Add(side.Mul(up * math.Sqrt(math.Max(0, 1-cos*cos))))
	first := FromTo(m.Sub(s), mid.Sub(s))
	p.G[a] = first.Mul(p.G[a])
	second := FromTo(first.Rot(e.Sub(m)), s.Add(dir.Mul(d)).Sub(mid))
	p.G[a+1] = second.Mul(first).Mul(p.G[a+1])
}
