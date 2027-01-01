package skeleton

// A movement that travels in a set (add-written-gestures D6). The floor it goes over is shortened and each place a foot comes down with it, the legs
// placed again: shorter steps, still feet. One that would be shortened to less than half crosses the set from side to side instead, where there is
// most room: nothing of the set stands in front of the figure's spot.

import "math"

// The room on the floor of a set, in metres: what a movement goes over from side to side and to and from who looks, and how far one that crosses the
// set goes from side to side.
const (
	RoomWide  = 2.0
	RoomDeep  = 1.4
	CrossWide = 5.0
	least     = .5 // nothing is shortened to less than this part of itself
)

// acrossFrom and acrossTo are the ways a movement may cross, in degrees from who looks: side on, a little towards them or a little away.
const acrossFrom, acrossTo = 75.0, 105.0

// Room gives the moments as a set draws them, the middle of where the hips go at the centre, and says whether they cross it. m is not changed; fps is
// how many moments of it make a second.
func Room(m []Pose, fps int) (out []Pose, crosses bool) {
	out = append([]Pose(nil), m...)
	if len(out) == 0 {
		return out, false
	}
	wide, deep, _ := over(out)
	k := part(wide, RoomWide, deep, RoomDeep)
	if k < least {
		crosses = true
		across(out)
		wide, deep, _ = over(out)
		k = max(least, part(wide, CrossWide, deep, RoomDeep))
	}
	if k < 1 {
		shorten(out, k, fps)
	}
	_, _, middle := over(out)
	for f := range out {
		out[f].Place(out[f].P[Hips].Sub(middle))
	}
	return out, crosses
}

// part is how much of a way of so much to a side and so much to and from fits in the room.
func part(wide, roomWide, deep, roomDeep float64) float64 {
	k := 1.0
	if wide > roomWide {
		k = roomWide / wide
	}
	if deep > roomDeep {
		k = math.Min(k, roomDeep/deep)
	}
	return k
}

// over is what the hips go over on the floor, and its middle.
func over(m []Pose) (wide, deep float64, middle Vec) {
	lo, hi := m[0].P[Hips], m[0].P[Hips]
	for _, p := range m {
		for _, a := range []int{0, 2} {
			lo[a], hi[a] = math.Min(lo[a], p.P[Hips][a]), math.Max(hi[a], p.P[Hips][a])
		}
	}
	return hi[0] - lo[0], hi[2] - lo[2], Vec{(lo[0] + hi[0]) / 2, 0, (lo[2] + hi[2]) / 2}
}

// across turns the whole motion so that the longest way it goes is from side to side, to the side it already went, and seen as much from the front as
// that leaves.
func across(m []Pose) {
	var way Vec
	for i := range m {
		for j := i + 1; j < len(m); j++ {
			v := m[j].P[Hips].Sub(m[i].P[Hips])
			v[1] = 0
			if v.Len() > way.Len() {
				way = v
			}
		}
	}
	var sin, cos float64 // where the hips look on the whole
	for _, p := range m {
		v := p.G[Hips].Rot(Vec{0, 0, 1})
		h := math.Atan2(v[0], v[2])
		sin, cos = sin+math.Sin(h), cos+math.Cos(h)
	}
	heading := math.Atan2(sin, cos) * 180 / math.Pi
	side := 1.0
	if way[0] < -.2*way.Len() {
		side = -1
	}
	from := math.Atan2(way[0], way[2]) * 180 / math.Pi
	turn := side*acrossFrom - from
	if other := side*acrossTo - from; math.Cos((heading+other)*math.Pi/180) > math.Cos((heading+turn)*math.Pi/180) {
		turn = other
	}
	q := Yaw(turn)
	_, _, middle := over(m)
	for f := range m {
		for j := range Joints {
			m[f].G[j] = q.Mul(m[f].G[j])
		}
		root := m[f].P[Hips].Sub(middle)
		m[f].Place(middle.Add(q.Rot(root)))
	}
}

// shorten makes the motion go over k of what it went, about the middle. A foot that bears weight comes down that much nearer and stays there; one in
// the air goes from where it was to where it will be; where neither foot comes down for long (lying, swimming) the legs go with the body.
func shorten(m []Pose, k float64, fps int) {
	on := [2][]bool{bearing(m, LeftLeg, fps), bearing(m, RightLeg, fps)}
	_, _, middle := over(m)
	root := make([]Vec, len(m)) // what the hips are moved by
	for f := range m {
		v := m[f].P[Hips].Sub(middle).Mul(k - 1)
		root[f] = Vec{v[0], 0, v[2]}
	}
	var want [2][]Vec // what each ankle is moved by, from where the moved hips leave it
	for i := range Legs {
		at := replanted(on[i], root, fps)
		want[i] = make([]Vec, len(m))
		for f := range m {
			want[i][f] = at[f].Sub(root[f])
		}
	}
	for f := range m {
		m[f].Place(m[f].P[Hips].Add(root[f]))
	}
	legsTo(m, want, fps)
	lock(m, on, fps) // and what still moved under its weight is held
}

// replanted is what a foot is moved by at each moment: the same all the while it bears weight, what the hips are moved by in the middle of that.
func replanted(on []bool, root []Vec, fps int) []Vec {
	at, held := make([]Vec, len(on)), make([]bool, len(on))
	for f := 0; f < len(on); {
		if !on[f] {
			f++
			continue
		}
		g := f
		var sum Vec
		for ; g < len(on) && on[g]; g++ {
			sum = sum.Add(root[g])
		}
		for i := f; i < g; i++ {
			at[i], held[i] = sum.Mul(1/float64(g-f)), true
		}
		f = g
	}
	ease := max(1, fps/2)
	for f := range on {
		if held[f] {
			continue
		}
		a, b := f-1, f+1
		for a >= 0 && !held[a] {
			a--
		}
		for b < len(on) && !held[b] {
			b++
		}
		if a >= 0 && b < len(on) && b-a <= fps { // a step: from one place to the next
			u := smooth(float64(f-a) / float64(b-a))
			at[f] = at[a].Mul(1 - u).Add(at[b].Mul(u))
			continue
		}
		at[f] = root[f]
		if a >= 0 && f-a < ease {
			u := smooth(1 - float64(f-a)/float64(ease))
			at[f] = at[f].Mul(1 - u).Add(at[a].Mul(u))
		}
		if b < len(on) && b-f < ease {
			u := smooth(1 - float64(b-f)/float64(ease))
			at[f] = at[f].Mul(1 - u).Add(at[b].Mul(u))
		}
	}
	return at
}

// Skate is how far, in millimetres, the feet of drawn go over the floor while those of as bear their weight, summed: what shows when a motion is moved
// about without its legs.
func Skate(as, drawn []Pose, fps int) float64 {
	return slide(drawn, [2][]bool{bearing(as, LeftLeg, fps), bearing(as, RightLeg, fps)})
}
