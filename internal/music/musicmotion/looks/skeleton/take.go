package skeleton

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
)

// A take keeps FPS moments a second: of each, where the hips are (millimetres) and how the Stored joints are turned in the world (x, y, z of a turn
// with w ≥ 0, in 1/32767). The other joints turn with their parent. All of it in int16, little endian, in base64.
const (
	FPS = 15
	// step is how many int16 a moment has.
	step = 3 + 3*23
)

// Stored are the joints a take keeps.
var Stored = [23]int{0, 1, 2, 3, 4, 5, 6, 10, 11, 12, 13, 16, 17, 18, 19, 22, 23, 24, 25, 26, 27, 28, 29}

// Encode writes moments that are already FPS a second.
func Encode(m []Pose) string {
	raw := make([]byte, 0, len(m)*step*2)
	push := func(v float64) {
		raw = binary.LittleEndian.AppendUint16(raw, uint16(int16(math.Round(math.Max(-32767, math.Min(32767, v))))))
	}
	for f := range m {
		for _, v := range m[f].P[Hips] {
			push(v * 1000)
		}
		for _, j := range Stored {
			q := m[f].G[j]
			n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
			if q[3] < 0 {
				n = -n
			}
			for k := range 3 {
				push(q[k] / n * 32767)
			}
		}
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// Decode reads the data of a take as the page does, with every joint placed. Data that is not a whole number of moments is refused.
func Decode(data string) ([]Pose, error) {
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, fmt.Errorf("the take is not base64: %w", err)
	}
	if len(raw) == 0 || len(raw)%(step*2) != 0 {
		return nil, fmt.Errorf("the take has %d bytes, not a whole number of moments of %d joints", len(raw), len(Stored))
	}
	out := make([]Pose, len(raw)/(step*2))
	for f := range out {
		at := raw[f*step*2:]
		v := func(i int) float64 { return float64(int16(binary.LittleEndian.Uint16(at[i*2:]))) }
		var full [Joints]bool
		for s, j := range Stored {
			x, y, z := v(3+3*s)/32767, v(4+3*s)/32767, v(5+3*s)/32767
			out[f].G[j] = Quat{x, y, z, math.Sqrt(math.Max(0, 1-x*x-y*y-z*z))}
			full[j] = true
		}
		for j := 1; j < Joints; j++ {
			if !full[j] {
				out[f].G[j] = out[f].G[Parents[j]]
			}
		}
		out[f].Place(Vec{v(0) / 1000, v(1) / 1000, v(2) / 1000})
	}
	return out, nil
}
