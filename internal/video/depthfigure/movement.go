package depthfigure

// movement.go: the poses of a kept movement at the rate of the control, and how far it travels.

import (
	"fmt"
	"math"

	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/music/musicmotion/looks/skeleton"
)

// Poses are the moments of a movement at fps a second: the take of the product (turned, its feet held, on its spot), read back and taken from its own
// rate to fps.
func Poses(m gestures.Motion, fps int) ([]skeleton.Pose, error) {
	take, _, err := gestures.Fit(m)
	if err != nil {
		return nil, err
	}
	from, err := skeleton.Decode(take.Data)
	if err != nil {
		return nil, err
	}
	if len(from) == 0 {
		return nil, fmt.Errorf("the movement has no moments")
	}
	n := int(math.Floor(float64(len(from)-1)*float64(fps)/float64(skeleton.FPS))) + 1
	out := make([]skeleton.Pose, n)
	for k := range out {
		at := float64(k) * float64(skeleton.FPS) / float64(fps)
		i := min(int(at), len(from)-1)
		out[k] = between(from[i], from[min(i+1, len(from)-1)], at-float64(i))
	}
	return out, nil
}

// between is the pose u of the way from a to b.
func between(a, b skeleton.Pose, u float64) skeleton.Pose {
	var p skeleton.Pose
	for j := range skeleton.Joints {
		sign := 1.0
		if a.G[j][0]*b.G[j][0]+a.G[j][1]*b.G[j][1]+a.G[j][2]*b.G[j][2]+a.G[j][3]*b.G[j][3] < 0 {
			sign = -1
		}
		var q skeleton.Quat
		length := 0.0
		for c := range 4 {
			q[c] = a.G[j][c]*(1-u) + b.G[j][c]*sign*u
			length += q[c] * q[c]
		}
		for c := range 4 {
			q[c] /= math.Sqrt(length)
		}
		p.G[j] = q
	}
	p.Place(a.P[0].Mul(1 - u).Add(b.P[0].Mul(u)))
	return p
}

// turned rotates a pose about the vertical.
func turned(p *skeleton.Pose, deg float64) {
	q := skeleton.Yaw(deg)
	for j := range skeleton.Joints {
		p.G[j] = q.Mul(p.G[j])
	}
	p.Place(q.Rot(p.P[0]))
}

// Travels is how far a movement goes, in metres, for it to be one that travels.
const Travels = 0.5

// travel is how far the hips get from where they start, along the floor; 0 when the movement stays where it is.
func travel(ps []skeleton.Pose) float64 {
	metres := 0.0
	for _, p := range ps {
		metres = math.Max(metres, math.Hypot(p.P[0][0]-ps[0].P[0][0], p.P[0][2]-ps[0].P[0][2]))
	}
	if metres <= Travels {
		return 0
	}
	return metres
}
