package depthfigure

// render.go: the camera that frames the movement as the picture is framed, and the tracer of the depth.

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

// The cuts of a person in a picture.
const (
	Full  = "full"  // the whole body, feet included
	Knees = "knees" // from the knees up
	Half  = "half"  // from the hips up
)

// Frame says where the person of the picture is, in pixels of the clip: the top of the head, the lowest part of the body that is shown (the feet for
// Full; the bottom edge, where the body is cut, for Knees and Half) and the middle of the head. Build is how broad the person is (Medium when empty).
type Frame struct {
	Cut       string
	Top, Low  float64
	MiddleOfX float64
	Build     Build
}

const (
	// lens is the vertical angle of the camera.
	lens = 34.0
	// farthest is the grey of the farthest point of the body: well apart from the black of the background.
	farthest = 90.0
	// crown is the top of the head over its joint, and sole the floor under the joints of a foot.
	crown, sole = 0.17, 0.035
)

type camera struct {
	at         vec
	tanX, tanY float64
	// What the camera sees is then made smaller (zoom, 1: as it is) and moved, in halves of the picture, to the right and up.
	zoom, right, up float64
}

// project is where a point is seen, in halves of the picture from its middle: x to the right, y up. ok is false behind the camera.
func (c camera) project(p vec) (x, y float64, ok bool) {
	depth := c.at[2] - p[2]
	if depth <= 0 {
		return 0, 0, false
	}
	return (p[0]-c.at[0])/(depth*c.tanX)*c.zoom + c.right, (p[1]-c.at[1])/(depth*c.tanY)*c.zoom + c.up, true
}

// ray is the direction of what is seen at x, y.
func (c camera) ray(x, y float64) vec {
	return vec{(x - c.right) / c.zoom * c.tanX, (y - c.up) / c.zoom * c.tanY, -1}.Unit()
}

// anchor is the height, in metres, of what is at Frame.Low in a pose.
func anchor(p *skeleton.Pose, cut string) float64 {
	switch cut {
	case Half:
		return p.P[skeleton.Hips][1]
	case Knees:
		return (p.P[23][1] + p.P[27][1]) / 2
	}
	low := math.Inf(1)
	for _, j := range []int{24, 25, 28, 29} { // ankles and toes
		low = math.Min(low, p.P[j][1])
	}
	return low - sole
}

// cameraFor is the level camera that puts the head and the cut of the pose where the frame says.
func cameraFor(p *skeleton.Pose, f Frame, w, h int) (camera, float64) {
	c := camera{tanY: math.Tan(lens * math.Pi / 360), zoom: 1}
	c.tanX = c.tanY * float64(w) / float64(h)
	head, hips := p.P[skeleton.Head], p.P[skeleton.Hips]
	top := head[1] + crown
	// a pose bent over or lying down has little height between the two: the distance is kept from that of half a body
	height := math.Max(top-anchor(p, f.Cut), 0.6)
	d := height * float64(h) / (2 * c.tanY * math.Max(f.Low-f.Top, float64(h)/4))
	c.at = vec{head[0] - (2*f.MiddleOfX/float64(w)-1)*d*c.tanX, top - (1-2*f.Top/float64(h))*d*c.tanY, hips[2] + d}
	return c, d
}

// Plan is a movement arranged for a clip: its poses, the camera and what was done to it.
type Plan struct {
	Poses []skeleton.Pose
	// Travel is how far the movement goes (0: it stays).
	Travel float64
	// Cut says that the clip was made shorter than asked so that the figure does not start too small.
	Cut bool
	// Smallest is the size of the figure at its farthest, against the size the picture gives it (1: the same).
	Smallest float64
	// Zoom is how much smaller than in the picture the figure is drawn so that the whole movement is inside it (1: the same), and Moved says that it
	// was moved for the same reason.
	Zoom  float64
	Moved bool
	// Leaves says that, even so, in some moment the head, the hands or the feet the picture shows are out of it.
	Leaves bool
	cam    camera
	build  Build
}

// smallestFigure is the least size a figure may start at, against that of the picture.
const smallestFigure = 0.5

// Arrange takes the poses of a movement from first on and makes a clip of pictures (one of the lengths given, longest first; the last pose is held when
// the movement ends a little before) framed as f says. A movement that travels ends, at its nearest, at the framing of the picture; it is cut to a
// shorter length when it would start below half that size. When the head, the hands or the feet would leave the picture, the figure is moved and, when
// that is not enough, made smaller, just as much as is needed.
func Arrange(all []skeleton.Pose, first int, lengths []int, f Frame, w, h int) (Plan, error) {
	if len(lengths) == 0 || first < 0 || first >= len(all) {
		return Plan{}, fmt.Errorf("there is no movement from that moment on")
	}
	var plan Plan
	for i, n := range lengths {
		ps := make([]skeleton.Pose, n)
		for k := range ps {
			ps[k] = all[min(first+k, len(all)-1)]
		}
		plan.Travel = travel(ps)
		// the pose the camera frames: the first of a movement that stays, the nearest of one that travels
		near := 0
		for k := range ps {
			if plan.Travel > 0 && ps[k].P[0][2] > ps[near].P[0][2] {
				near = k
			}
		}
		cam, d := cameraFor(&ps[near], f, w, h)
		plan.Poses, plan.cam, plan.Smallest, plan.Cut, plan.build = ps, cam, 1, i > 0, f.Build
		if plan.Travel > 0 {
			for k := range ps {
				plan.Smallest = math.Min(plan.Smallest, d/(d+math.Max(ps[near].P[0][2]-ps[k].P[0][2], 0)))
			}
		}
		if plan.Smallest >= smallestFigure {
			break
		}
	}
	plan.keepInside(f, w, h)
	return plan, nil
}

const (
	// edge is how near the border of the picture what was moved inside is left, and over how far past it a part may be before anything is done: in
	// halves of the picture.
	edge, past = 0.98, 1.02
	// leastZoom is the smallest a figure is made to keep it inside: below that it is no longer the person of the picture.
	leastZoom = 0.6
)

// box is what a set of points takes of the picture.
type box struct{ left, right, bottom, top float64 }

// taken is the box of what has to be seen of the whole clip: the head and, when the picture shows them, the hands and the feet. What the frame cuts off
// (the hands hanging by the side of a body cut at the hips) is out of the picture by design.
func (plan *Plan) taken(cut string) box {
	b := box{math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)}
	add := func(p vec) {
		if x, y, ok := plan.cam.project(p); ok {
			b.left, b.right = math.Min(b.left, x), math.Max(b.right, x)
			b.bottom, b.top = math.Min(b.bottom, y), math.Max(b.top, y)
		}
	}
	for k := range plan.Poses {
		p := &plan.Poses[k]
		add(p.P[skeleton.Head].Add(v(0, crown, 0)))
		add(p.P[skeleton.Head])
		low := math.Inf(-1)
		if cut != Full {
			low = anchor(p, cut)
		}
		for _, j := range []int{skeleton.LeftHand, skeleton.RightHand} {
			if p.P[j][1] >= low {
				add(p.P[j])
			}
		}
		if cut == Full {
			for _, j := range []int{24, 25, 28, 29} { // ankles and toes
				add(p.P[j])
			}
		}
	}
	return b
}

// inside says whether a box is in the picture, give or take.
func (b box) inside() bool {
	return b.left >= -past && b.right <= past && b.bottom >= -past && b.top <= past
}

// shift is the least move that puts low..high between the edges; when it does not fit, the two ends are left out alike.
func shift(low, high float64) float64 {
	if high-low > 2*edge {
		return -(low + high) / 2
	}
	return math.Max(-edge-low, math.Min(0, edge-high))
}

// keepInside moves the figure and makes it smaller, only as much as needed, so that what has to be seen is inside the picture. It grows smaller about
// the point of the picture where the person stands, so the feet stay where they were.
func (plan *Plan) keepInside(f Frame, w, h int) {
	plan.Zoom = 1
	b := plan.taken(f.Cut)
	if b.inside() {
		return
	}
	zoom := math.Min(1, math.Min(2*edge/(b.right-b.left), 2*edge/(b.top-b.bottom)))
	zoom = math.Max(zoom, leastZoom)
	x, y := 2*f.MiddleOfX/float64(w)-1, 1-2*f.Low/float64(h)
	about := func(value, at float64) float64 { return at + zoom*(value-at) }
	right := shift(about(b.left, x), about(b.right, x))
	up := shift(about(b.bottom, y), about(b.top, y))
	plan.cam.zoom, plan.cam.right, plan.cam.up = zoom, x*(1-zoom)+right, y*(1-zoom)+up
	plan.Zoom = zoom
	plan.Moved = math.Abs(right) > .005 || math.Abs(up) > .005
	plan.Leaves = !plan.taken(f.Cut).inside()
}

// smallest is the distance to the body: the nearest piece, or the pieces melted where they are within blend of each other.
func smallest(a, b, blend float64) float64 {
	if blend <= 0 {
		return math.Min(a, b)
	}
	h := math.Max(blend-math.Abs(a-b), 0) / blend
	return math.Min(a, b) - h*h*blend*.25
}

// depthOf is the distance along the view of what each of w×h rays hits, and 0 where it hits nothing.
func depthOf(b body, c camera, w, h int) []float64 {
	out := make([]float64, w*h)
	var wg sync.WaitGroup
	workers := runtime.NumCPU()
	for n := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			near := make([]int, 0, len(b.solids))
			for y := n; y < h; y += workers {
				for x := range w {
					d := c.ray(2*(float64(x)+.5)/float64(w)-1, 1-2*(float64(y)+.5)/float64(h))
					near = near[:0]
					from, to := math.Inf(1), 0.0
					for i, s := range b.solids {
						oc := s.centre.Sub(c.at)
						along := oc.Dot(d)
						r := s.radius + b.blend
						off := oc.Dot(oc) - along*along
						if off > r*r {
							continue
						}
						half := math.Sqrt(r*r - off)
						near = append(near, i)
						from, to = math.Min(from, along-half), math.Max(to, along+half)
					}
					for t, steps := math.Max(from, 0), 0; t <= to && steps < 160; steps++ {
						p := c.at.Add(d.Mul(t))
						best := math.Inf(1)
						for _, i := range near {
							best = smallest(best, b.solids[i].dist(p), b.blend)
						}
						if best < .0015 {
							out[y*w+x] = t * -d[2]
							break
						}
						t += math.Max(best*.9, .001)
					}
				}
			}
		}()
	}
	wg.Wait()
	return out
}

// Draw writes every pose of the plan into dir as %04d.png, grey in three channels, w×h, with one range of depth for the whole clip (or the light would
// beat from picture to picture). dir is emptied first. stop, when not nil, is asked before each picture.
func Draw(plan Plan, w, h int, dir string, stop func() error) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	const over = 2 // rays a side for each pixel
	depths := make([][]float64, len(plan.Poses))
	var seen []float64
	for i := range plan.Poses {
		if stop != nil {
			if err := stop(); err != nil {
				return err
			}
		}
		depths[i] = depthOf(person(&plan.Poses[i], plan.build), plan.cam, w*over, h*over)
		for k := 0; k < len(depths[i]); k += 97 {
			if depths[i][k] > 0 {
				seen = append(seen, depths[i][k])
			}
		}
	}
	if len(seen) == 0 {
		return fmt.Errorf("no picture has a body in it: the movement leaves the picture")
	}
	slices.Sort(seen)
	near, far := seen[len(seen)/200], seen[len(seen)*199/200] // one range for the whole clip, without the odd fingertip
	if far <= near {
		far = near + .01
	}
	for i, d := range depths {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				sum := 0.0
				for dy := range over {
					for dx := range over {
						if z := d[(y*over+dy)*w*over+x*over+dx]; z > 0 {
							u := math.Max(0, math.Min(1, (1/z-1/far)/(1/near-1/far)))
							sum += farthest + (255-farthest)*u
						}
					}
				}
				g := uint8(math.Round(sum / (over * over)))
				copy(img.Pix[(y*w+x)*4:], []byte{g, g, g, 255})
			}
		}
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%04d.png", i+1)))
		if err != nil {
			return err
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}
