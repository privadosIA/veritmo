package depthfigure

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

// walk is n poses of a figure with its arms down that looks towards +z, the camera, and goes metres along (dx, dz).
func walk(n int, metres, dx, dz float64) []skeleton.Pose {
	out := make([]skeleton.Pose, n)
	for k := range out {
		out[k] = standing()
		at := metres * float64(k) / float64(n-1)
		out[k].Place(skeleton.Vec{at * dx, 1, at * dz})
	}
	return out
}

var frame = Frame{Cut: Full, Top: 60, Low: 790, MiddleOfX: 240}

// walking is a walk forwards along (dx, dz): the figure looks where it goes.
func walking(n int, metres, dx, dz float64) []skeleton.Pose {
	out := walk(n, metres, 0, 1)
	for k := range out {
		turned(&out[k], math.Atan2(dx, dz)*180/math.Pi)
	}
	return out
}

func TestFace_AWalkComesTowardsTheCameraWhateverItsDirection(t *testing.T) {
	for name, d := range map[string][2]float64{"to the right": {1, 0}, "to the left": {-1, 0}, "away": {0, -1}, "towards": {0, 1}} {
		ps := walking(33, 1.5, d[0], d[1])
		Face(ps, 0)
		plan, err := Arrange(ps, 0, []int{33}, frame, 480, 832)
		if err != nil {
			t.Fatal(err)
		}
		first, last := plan.Poses[0].P[skeleton.Hips], plan.Poses[32].P[skeleton.Hips]
		if plan.Travel < 1.4 || last[2]-first[2] < 1.4 || math.Abs(last[0]-first[0]) > .01 {
			t.Errorf("%s: travel %.2f, from %v to %v", name, plan.Travel, first, last)
		}
		if plan.Smallest >= 1 || plan.Smallest < smallestFigure {
			t.Errorf("%s: smallest %.2f", name, plan.Smallest)
		}
	}
	// asked with its back to the camera, the same walk goes away
	ps := walking(33, 1.5, 1, 0)
	Face(ps, 180)
	if d := ps[32].P[skeleton.Hips][2] - ps[0].P[skeleton.Hips][2]; d > -1.4 {
		t.Errorf("with its back: it comes %.2f m nearer", d)
	}
}

func TestFacing(t *testing.T) {
	for said, want := range map[string]float64{
		"a person dances happily": 0,
		"a person turns around, stays with their back to us for a moment and then turns back to face us": 0,
		"una persona se gira y se queda de espaldas":                                                     0,
		"a person waves with their back to the camera":                                                   180,
		"una persona saluda de espaldas":                                                                 180,
		"a person starts with their back to us and turns around":                                         180,
		"a person bends their back":                                                                      0,
		"a person walks in profile":                                                                      90,
		"una persona baila de perfil":                                                                    90,
		"una persona se mueve de lado a lado":                                                            0,
		"a person steps sideways":                                                                        0,
	} {
		if got := Facing(said); got != want {
			t.Errorf("%q: %.0f, not %.0f", said, got, want)
		}
	}
}

func TestArrange_ALongWalkIsCutSoThatTheFigureIsNotTiny(t *testing.T) {
	long := walking(81, 12, 0, 1)
	plan, err := Arrange(long, 0, []int{81, 65, 49, 33}, frame, 480, 832)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Cut || len(plan.Poses) >= 81 {
		t.Errorf("cut %v, %d poses, smallest %.2f", plan.Cut, len(plan.Poses), plan.Smallest)
	}
	// a movement that stays is framed as it is
	still, err := Arrange(walk(81, .2, 1, 0), 0, []int{81}, frame, 480, 832)
	if err != nil || still.Travel != 0 || still.Smallest != 1 || still.Cut {
		t.Errorf("%+v %v", still.Travel, err)
	}
}

func TestDraw_TheFigureIsWhereTheFrameSays(t *testing.T) {
	plan, err := Arrange(walk(3, 0, 1, 0), 0, []int{3}, frame, 480, 832)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "control")
	if err := Draw(plan, 480, 832, dir, nil); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(dir, "0001.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	top, bottom := 832, 0
	for y := range 832 {
		for x := range 480 {
			if r, _, _, _ := img.At(x, y).RGBA(); r>>8 > 40 {
				top, bottom = min(top, y), max(bottom, y)
			}
		}
	}
	if top < 40 || top > 90 || bottom < 760 || bottom > 815 {
		t.Errorf("the figure goes from %d to %d, the frame says %v to %v", top, bottom, frame.Top, frame.Low)
	}
}

// lowered is a figure that stands and, in its last moment, has gone down metres.
func lowered(metres float64) []skeleton.Pose {
	ps := walk(33, 0, 1, 0)
	for j := range skeleton.Joints {
		ps[32].P[j][1] -= metres
	}
	return ps
}

func TestArrange_TheFigureIsKeptInsideThePicture(t *testing.T) {
	centred := Frame{Cut: Full, Top: 60, Low: 790, MiddleOfX: 416}
	stays, err := Arrange(walk(33, 0, 1, 0), 0, []int{33}, centred, 832, 832)
	if err != nil || stays.Leaves || stays.Moved || stays.Zoom != 1 {
		t.Fatalf("standing still: %+v %v", stays.Zoom, err)
	}
	// a little too low: it is made to fit, and nothing is left to warn of
	sinks, err := Arrange(lowered(.3), 0, []int{33}, centred, 832, 832)
	if err != nil || sinks.Leaves || sinks.Zoom >= 1 || sinks.Zoom < leastZoom {
		t.Errorf("a little under the picture: zoom %.2f moved %v leaves %v %v", sinks.Zoom, sinks.Moved, sinks.Leaves, err)
	}
	if b := sinks.taken(Full); !b.inside() {
		t.Errorf("what is left: %+v", b)
	}
	// far too low: it is made as small as it may be, and it is said
	gone, err := Arrange(lowered(3), 0, []int{33}, centred, 832, 832)
	if err != nil || !gone.Leaves || gone.Zoom != leastZoom {
		t.Errorf("far under the picture: zoom %.2f leaves %v %v", gone.Zoom, gone.Leaves, err)
	}
}

func TestBuildFor_EachBuildIsReadAsItself(t *testing.T) {
	last := 0.0
	for _, b := range Builds {
		width := buildWidths()[b]
		if width <= last || BuildFor(width) != b {
			t.Errorf("%s: width %.3f after %.3f, read as %s", b, width, last, BuildFor(width))
		}
		last = width
	}
}

func TestTurnsItsBack(t *testing.T) {
	ps := walk(5, 0, 0, 1)
	if TurnsItsBack(ps) {
		t.Error("facing the camera")
	}
	turned(&ps[3], 100)
	if TurnsItsBack(ps) {
		t.Error("side on is not its back")
	}
	turned(&ps[4], 180)
	if !TurnsItsBack(ps) {
		t.Error("it looks away")
	}
}

func TestSlow_AHeadThatDropsFastTakesLonger(t *testing.T) {
	// a metre down in half a second, at 16 poses a second
	ps := make([]skeleton.Pose, 33)
	for k := range ps {
		ps[k] = standing()
		ps[k].Place(skeleton.Vec{0, 2 - math.Min(1, float64(k)/8), 0})
	}
	slow := Slow(ps, 16)
	if len(slow) < 37 {
		t.Fatalf("%d poses from %d", len(slow), len(ps))
	}
	for k := 4; k < len(slow); k++ {
		if v := math.Abs(slow[k].P[skeleton.Head][1]-slow[k-4].P[skeleton.Head][1]) * 4; v > fastestHead*1.25 {
			t.Errorf("%.2f m/s at pose %d", v, k)
		}
	}
	// coming towards the camera, and standing, are left as they are
	if near := Slow(walk(33, 6, 0, 1), 16); len(near) != 33 {
		t.Errorf("a walk towards the camera: %d poses", len(near))
	}
}
