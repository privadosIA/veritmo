// Package depthfigure draws a written movement as the control of motion control: a body of ordinary proportions, as depth on black, near light, with
// a still camera that frames it as the person of a picture is framed. The body is built of simple solids on the joints of the figure of the films; it
// is ours, and SMPL-X is not used.
package depthfigure

import (
	"math"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

type vec = skeleton.Vec

// solid is a piece of a body: how far a point is from its skin, and a ball that holds it all.
type solid struct {
	dist   func(vec) float64
	centre vec
	radius float64
}

// body is the pieces of one pose; blend is how far the pieces melt into each other (0: each keeps its edge).
type body struct {
	solids []solid
	blend  float64
}

func v(x, y, z float64) vec { return vec{x, y, z} }

// cone is a round cone from a (radius ra) to b (radius rb).
func cone(a, b vec, ra, rb float64) solid {
	ab := b.Sub(a)
	l2 := ab.Dot(ab)
	rr := ra - rb
	a2 := l2 - rr*rr
	il2 := 1 / l2
	d := func(p vec) float64 {
		pa := p.Sub(a)
		y := pa.Dot(ab)
		z := y - l2
		xv := pa.Mul(l2).Sub(ab.Mul(y))
		x2 := xv.Dot(xv)
		y2, z2 := y*y*l2, z*z*l2
		k := math.Copysign(1, rr) * rr * rr * x2
		if math.Copysign(1, z)*a2*z2 > k {
			return math.Sqrt(x2+z2)*il2 - rb
		}
		if math.Copysign(1, y)*a2*y2 < k {
			return math.Sqrt(x2+y2)*il2 - ra
		}
		return (math.Sqrt(x2*a2*il2)+y*rr)*il2 - ra
	}
	return solid{dist: d, centre: a.Add(b).Mul(.5), radius: math.Sqrt(l2)/2 + math.Max(ra, rb)}
}

func inverse(q skeleton.Quat) skeleton.Quat { return skeleton.Quat{-q[0], -q[1], -q[2], q[3]} }

// egg is an ellipsoid of radii r, turned by q.
func egg(c vec, q skeleton.Quat, r vec) solid {
	back := inverse(q)
	d := func(p vec) float64 {
		l := back.Rot(p.Sub(c))
		k0 := v(l[0]/r[0], l[1]/r[1], l[2]/r[2]).Len()
		k1 := v(l[0]/(r[0]*r[0]), l[1]/(r[1]*r[1]), l[2]/(r[2]*r[2])).Len()
		if k1 < 1e-9 {
			return -math.Min(r[0], math.Min(r[1], r[2]))
		}
		return k0 * (k0 - 1) / k1
	}
	return solid{dist: d, centre: c, radius: math.Max(r[0], math.Max(r[1], r[2]))}
}

// on is a point given from a joint, as its bone is turned.
func on(p *skeleton.Pose, j int, x, y, z float64) vec { return p.P[j].Add(p.G[j].Rot(v(x, y, z))) }

// Build is how broad the body of the control is: the control is what the model draws, so a thin one gives a thin person.
type Build string

// The three sizes.
const (
	Slim   Build = "slim"
	Medium Build = "medium"
	Broad  Build = "broad"
)

// Builds are the sizes, thinnest first.
var Builds = []Build{Slim, Medium, Broad}

// sizes say how thick the flesh of each build is, against the slim one, and how much farther out its shoulders are (metres a side).
var sizes = map[Build]struct{ flesh, span float64 }{Slim: {1, 0}, Medium: {1.18, .018}, Broad: {1.4, .042}}

// widened is the pose with the arms, and half as much the legs, moved out from the middle.
func widened(p *skeleton.Pose, span float64) skeleton.Pose {
	out := *p
	for _, side := range []struct {
		from, to, root int
		by             float64
	}{{11, 15, 3, span}, {17, 21, 3, -span}, {22, 25, 0, span / 2}, {26, 29, 0, -span / 2}} {
		by := p.G[side.root].Rot(v(side.by, 0, 0))
		for j := side.from; j <= side.to; j++ {
			out.P[j] = p.P[j].Add(by)
		}
	}
	return out
}

func person(from *skeleton.Pose, build Build) body {
	size, ok := sizes[build]
	if !ok {
		size = sizes[Medium]
	}
	wide := widened(from, size.span)
	p, k := &wide, size.flesh
	var s []solid
	P := p.P
	// head, with the jaw under it, and the neck: the face comes from the picture, so the head is the same in every build
	s = append(s, egg(on(p, 6, 0, .085, .012), p.G[6], v(.078, .108, .095)))
	s = append(s, egg(on(p, 6, 0, .040, .040), p.G[6], v(.060, .048, .062)))
	s = append(s, cone(P[4], on(p, 6, 0, .035, .005), .058*math.Sqrt(k), .050*math.Sqrt(k)))
	// the trunk: hips, waist, ribs, and the slope from the neck to the shoulders. A broader person is straighter: the waist grows more than the hips
	hips, waist := 1+(k-1)*.35, 1+(k-1)*1.15
	s = append(s, egg(on(p, 0, 0, -.025, .002), p.G[0], v(.165*hips, .120, .112*k)))
	s = append(s, egg(on(p, 2, 0, .030, .006), p.G[2], v(.135*waist, .135, .098*k)))
	s = append(s, egg(on(p, 3, 0, .120, .004), p.G[3], v(.162*k, .175, .115*k)))
	s = append(s, cone(P[0], P[3], .112*waist, .120*k))
	for _, arm := range [][4]int{{11, 12, 13, 15}, {17, 18, 19, 21}} {
		s = append(s, cone(on(p, 4, 0, -.010, -.010), P[arm[0]], .062*k, .056*k))
		s = append(s, cone(P[arm[0]], P[arm[1]], .056*k, .038*k))
		s = append(s, cone(P[arm[1]], P[arm[2]], .041*k, .026*math.Sqrt(k)))
		palm := P[arm[2]].Mul(.45).Add(P[arm[3]].Mul(.55))
		s = append(s, cone(P[arm[2]], palm, .027, .032))
		s = append(s, cone(palm, P[arm[3]], .028, .013))
		s = append(s, cone(P[arm[2]], P[arm[2]+1], .022, .012))
	}
	for _, l := range [][4]int{{22, 23, 24, 25}, {26, 27, 28, 29}} {
		s = append(s, cone(P[l[0]], P[l[1]], .092*hips, .055*k))
		s = append(s, cone(P[l[1]], P[l[2]], .055*k, .036*math.Sqrt(k)))
		calf := P[l[1]].Mul(.68).Add(P[l[2]].Mul(.32))
		s = append(s, egg(calf.Add(p.G[l[1]].Rot(v(0, 0, -.014))), p.G[l[1]], v(.052*k, .105, .052*k)))
		s = append(s, cone(on(p, l[2], 0, -.040, -.020), on(p, l[3], 0, -.008, 0), .042, .036))
		s = append(s, cone(on(p, l[3], 0, -.008, 0), on(p, l[3], 0, -.012, .055), .036, .024))
	}
	return body{solids: s, blend: .022}
}
