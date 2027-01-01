// Package skeleton is the body the figure of the looks moves on: the 30 joints of SOMA that Kimodo gives (metres, y up, the body facing +z), how
// their turns place them, and the take, the small form in which a movement is kept and drawn (the format of looks/figure.json and figure.js).
package skeleton

import "math"

// Vec is a point or a direction.
type Vec [3]float64

// Add is a + b.
func (a Vec) Add(b Vec) Vec { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

// Sub is a - b.
func (a Vec) Sub(b Vec) Vec { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

// Mul is a, k times as long.
func (a Vec) Mul(k float64) Vec { return Vec{a[0] * k, a[1] * k, a[2] * k} }

// Dot is the scalar product.
func (a Vec) Dot(b Vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// Len is the length.
func (a Vec) Len() float64 { return math.Sqrt(a.Dot(a)) }

// Unit is a with length 1, or up when it has none.
func (a Vec) Unit() Vec {
	if l := a.Len(); l > 1e-9 {
		return a.Mul(1 / l)
	}
	return Vec{0, 1, 0}
}

// Cross is the vector product.
func (a Vec) Cross(b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// Quat is a turn as x, y, z, w.
type Quat [4]float64

// Mul is the turn b and then a.
func (a Quat) Mul(b Quat) Quat {
	return Quat{a[3]*b[0] + a[0]*b[3] + a[1]*b[2] - a[2]*b[1], a[3]*b[1] - a[0]*b[2] + a[1]*b[3] + a[2]*b[0],
		a[3]*b[2] + a[0]*b[1] - a[1]*b[0] + a[2]*b[3], a[3]*b[3] - a[0]*b[0] - a[1]*b[1] - a[2]*b[2]}
}

// Rot turns v.
func (a Quat) Rot(v Vec) Vec {
	r := a.Mul(Quat{v[0], v[1], v[2], 0}).Mul(Quat{-a[0], -a[1], -a[2], a[3]})
	return Vec{r[0], r[1], r[2]}
}

// Yaw is a turn of deg degrees about the vertical.
func Yaw(deg float64) Quat {
	h := deg * math.Pi / 360
	return Quat{0, math.Sin(h), 0, math.Cos(h)}
}

// FromTo is the shortest turn that takes the direction a to the direction b.
func FromTo(a, b Vec) Quat {
	a, b = a.Unit(), b.Unit()
	c := a.Cross(b)
	q := Quat{c[0], c[1], c[2], 1 + a.Dot(b)}
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n < 1e-9 {
		return Quat{1, 0, 0, 0}
	}
	return Quat{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}

// The joints by name; a leg is the four that start at LeftLeg or RightLeg: hip, knee, ankle and toes.
const (
	Joints    = 30
	Hips      = 0
	Chest     = 3
	Head      = 6
	LeftHand  = 13
	RightHand = 19
	LeftLeg   = 22
	RightLeg  = 26
)

// Parents is the joint each one hangs from and Offsets where it is from there.
var Parents = [Joints]int{-1, 0, 1, 2, 3, 4, 5, 6, 6, 6, 3, 10, 11, 12, 13, 13, 3, 16, 17, 18, 19, 19, 0, 22, 23, 24, 0, 26, 27, 28}

// Offsets are the lengths of the bones, those of kimodo.cpp.
var Offsets = [Joints]Vec{
	{0, 0, 0}, {-.0001, .0500, -.0005}, {0, .0713, -.0003}, {0, .0755, -.0082}, {-.0018, .2631, -.0055}, {0, .0771, .0230}, {0, .0613, .0195}, {0, .0048, .0309},
	{.0321, .0538, .0759}, {-.0322, .0536, .0756}, {.0162, .2324, .0511}, {.1492, 0, -.0550}, {.2874, 0, 0}, {.2709, 0, 0}, {.1227, -.0322, .0483}, {.1901, -.0031, -.0003},
	{-.0138, .2318, .0521}, {-.1504, 0, -.0555}, {-.2874, 0, 0}, {-.2713, 0, 0}, {-.1226, -.0321, .0480}, {-.1900, -.0031, -.0003}, {.1004, -.0843, .0260}, {0, -.4322, -.0080},
	{0, -.4216, -.0348}, {0, -.0506, .1323}, {-.1005, -.0830, .0262}, {0, -.4336, -.0081}, {0, -.4212, -.0348}, {0, -.0508, .1328},
}

// Pose is one moment: where each joint is and how its bone is turned in the world.
type Pose struct {
	P [Joints]Vec
	G [Joints]Quat
}

// Place finds the positions from the root and the turns.
func (p *Pose) Place(root Vec) {
	p.P[0] = root
	for j := 1; j < Joints; j++ {
		p.P[j] = p.P[Parents[j]].Add(p.G[Parents[j]].Rot(Offsets[j]))
	}
}
