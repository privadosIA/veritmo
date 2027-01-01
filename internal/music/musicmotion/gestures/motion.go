package gestures

import (
	"encoding/binary"
	"fmt"
	"math"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

// MotionFPS is how many moments a second the model gives.
const MotionFPS = 30

// mostFrames is the longest motion that is read: 10 s, what the model makes.
const mostFrames = 10 * MotionFPS

// Motion is a movement as the model gave it: of each moment, the hips (x, y, z in metres) and the turn of each of the 30 joints from its parent
// (x, y, z, w), as float32. It is what is kept besides the take, so that the take can be made again when the fitting improves.
type Motion struct {
	Root  []float32
	Turns []float32
}

// Frames is how many moments it has.
func (m Motion) Frames() int { return len(m.Root) / 3 }

// Check refuses what is not a motion of the 30 joints: a wrong size, a value that is no number or a place too far to be a person's.
func (m Motion) Check() error {
	n := m.Frames()
	switch {
	case n < MotionFPS || n > mostFrames:
		return fmt.Errorf("the motion has %d moments; it takes from %d to %d", n, MotionFPS, mostFrames)
	case len(m.Root) != n*3 || len(m.Turns) != n*skeleton.Joints*4:
		return fmt.Errorf("the motion is not of %d joints: %d places and %d turns for %d moments", skeleton.Joints, len(m.Root), len(m.Turns), n)
	}
	for _, v := range m.Root {
		if x := float64(v); math.IsNaN(x) || math.Abs(x) > 30 {
			return fmt.Errorf("the motion puts the body at %v metres", v)
		}
	}
	for i := 0; i < len(m.Turns); i += 4 {
		length := 0.0
		for _, v := range m.Turns[i : i+4] {
			length += float64(v) * float64(v)
		}
		if math.IsNaN(length) || length < .5 || length > 1.5 {
			return fmt.Errorf("the motion has a turn that is no turn (moment %d, joint %d)", i/(skeleton.Joints*4)+1, i/4%skeleton.Joints)
		}
	}
	return nil
}

// Floats reads float32 numbers, little endian, as the engine writes them.
func Floats(b []byte) []float32 {
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return out
}

// Bytes is the other way.
func Bytes(v []float32) []byte {
	out := make([]byte, 0, len(v)*4)
	for _, x := range v {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(x))
	}
	return out
}

// poses places every joint of every moment.
func (m Motion) poses() []skeleton.Pose {
	out := make([]skeleton.Pose, m.Frames())
	for f := range out {
		for j := range skeleton.Joints {
			k := (f*skeleton.Joints + j) * 4
			local := skeleton.Quat{float64(m.Turns[k]), float64(m.Turns[k+1]), float64(m.Turns[k+2]), float64(m.Turns[k+3])}
			if j == 0 {
				out[f].G[j] = local
			} else {
				out[f].G[j] = out[f].G[skeleton.Parents[j]].Mul(local)
			}
		}
		out[f].Place(skeleton.Vec{float64(m.Root[f*3]), float64(m.Root[f*3+1]), float64(m.Root[f*3+2])})
	}
	return out
}
