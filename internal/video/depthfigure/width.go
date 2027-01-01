package depthfigure

// width.go: how broad the person of a picture is, and which of the three builds is nearest. The measure is taken in the same way on the mask of the
// picture and on each build drawn standing with its arms down.

import (
	"math"
	"slices"
	"sync"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

// The band of a standing body the width is read in, from the top of the head down, as parts of its whole height: the shoulders and the top of the
// chest, with the upper arms.
const bandFrom, bandTo = .19, .25

// ShoulderWidth is the width of a silhouette at its shoulders as a part of the whole height of the person: the median, over the rows of the band, of
// the run of lit pixels that holds the column of the head. top is the top of the head and height the pixels of the whole body (more than what is seen
// of one that is cut). 0 when it cannot be read.
func ShoulderWidth(lit func(x, y int) bool, w, h int, top, height, headX float64) float64 {
	if height <= 0 {
		return 0
	}
	var widths []int
	mid := min(max(int(headX), 0), w-1)
	for y := int(top + bandFrom*height); y <= int(top+bandTo*height) && y < h; y++ {
		if y < 0 || !lit(mid, y) {
			continue
		}
		from, to := mid, mid
		for from > 0 && lit(from-1, y) {
			from--
		}
		for to < w-1 && lit(to+1, y) {
			to++
		}
		widths = append(widths, to-from+1)
	}
	if len(widths) == 0 {
		return 0
	}
	slices.Sort(widths)
	return float64(widths[len(widths)/2]) / height
}

// standing is a pose upright with the arms down, a little apart from the body.
func standing() skeleton.Pose {
	var p skeleton.Pose
	for j := range skeleton.Joints {
		p.G[j] = skeleton.Quat{0, 0, 0, 1}
	}
	down := 80 * math.Pi / 360 // half of the angle the arm turns about the axis towards the camera
	for j := 11; j <= 15; j++ {
		p.G[j] = skeleton.Quat{0, 0, -math.Sin(down), math.Cos(down)}
	}
	for j := 17; j <= 21; j++ {
		p.G[j] = skeleton.Quat{0, 0, math.Sin(down), math.Cos(down)}
	}
	p.Place(skeleton.Vec{0, 1, 0})
	return p
}

// buildWidths are the ShoulderWidth of each build, drawn once.
var buildWidths = sync.OnceValue(func() map[Build]float64 {
	const w, h = 240, 416
	pose := standing()
	f := Frame{Cut: Full, Top: 20, Low: 396, MiddleOfX: w / 2}
	out := map[Build]float64{}
	for _, b := range Builds {
		cam, _ := cameraFor(&pose, f, w, h)
		d := depthOf(person(&pose, b), cam, w, h)
		out[b] = ShoulderWidth(func(x, y int) bool { return d[y*w+x] > 0 }, w, h, f.Top, f.Low-f.Top, w/2)
	}
	return out
})

// BuildFor is the build whose shoulders are nearest to a width read with ShoulderWidth.
func BuildFor(width float64) Build {
	best, off := Medium, math.Inf(1)
	for _, b := range Builds {
		if d := math.Abs(buildWidths()[b] - width); d < off {
			best, off = b, d
		}
	}
	return best
}
