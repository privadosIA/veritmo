package pattern

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"

	"veritmo/internal/project/config"
)

// Rate is the sample rate of a rendered pattern: the one of the kits' one-shots, so no sound is resampled.
const Rate = 44100

// Ceiling is the highest peak a render has: a pattern that sums above it is brought down as a whole, so the hits keep their proportions.
const Ceiling = 0.98

// MaxSeconds bounds a render (a pattern is laid on a song, and a song is a few minutes: this is about forty).
const MaxSeconds = 2400

// Rendered is a pattern as audio: two channels of float samples at Rate.
type Rendered struct {
	Left, Right []float32
	// Hits is how many sounds were placed (a hit that falls past the end of the song is not counted).
	Hits int
	// Gain is what the whole render was multiplied by to stay under Ceiling (1 when it did not need it).
	Gain float64
}

// Seconds is the length of the render.
func (r Rendered) Seconds() float64 { return float64(len(r.Left)) / Rate }

// ErrNothingToPlay is returned when the pattern would make no sound: every row is muted or off, or its hits fall past the end of the song.
var ErrNothingToPlay = errors.New("the pattern plays nothing: every step is off, muted, or falls past the end of the song")

// Render places the one-shots of the pattern on the grid: each hit is added where it falls, scaled by its velocity and its row's volume and panned with a
// balance law (the side away from the pan keeps its level, the other falls to zero at the far end), then the sum is held under Ceiling. sounds are the mono
// samples at Rate of each sound the rows name. The result is as long as the song (seconds), so it lines up with the other parts of the mix.
func Render(p config.Pattern, g Grid, sounds map[string][]float32, seconds float64) (Rendered, error) {
	if seconds <= 0 || seconds > MaxSeconds {
		return Rendered{}, fmt.Errorf("the song lasts %.0f s: a pattern is laid on a song of up to %d s", seconds, MaxSeconds)
	}
	hits, err := Hits(p, g)
	if err != nil {
		return Rendered{}, err
	}
	n := int(math.Round(seconds * Rate))
	out := Rendered{Left: make([]float32, n), Right: make([]float32, n), Gain: 1}
	for _, h := range hits {
		start := int(math.Round(h.At * Rate))
		if start < 0 || start >= n {
			continue
		}
		row := p.Rows[h.Row]
		x, ok := sounds[row.Sound]
		if !ok {
			return Rendered{}, fmt.Errorf("the sound %q is not in the kit %q", row.Sound, p.Kit)
		}
		pan := row.PanOf()
		gl, gr := 1.0, 1.0
		if pan > 0 {
			gl = 1 - pan
		} else {
			gr = 1 + pan
		}
		amp := h.Velocity * row.VolumeOf()
		gl, gr = gl*amp, gr*amp
		for i, v := range x {
			if start+i >= n {
				break
			}
			out.Left[start+i] += float32(float64(v) * gl)
			out.Right[start+i] += float32(float64(v) * gr)
		}
		out.Hits++
	}
	if out.Hits == 0 {
		return Rendered{}, ErrNothingToPlay
	}
	peak := 0.0
	for i := range out.Left {
		peak = math.Max(peak, math.Max(math.Abs(float64(out.Left[i])), math.Abs(float64(out.Right[i]))))
	}
	if peak > Ceiling {
		out.Gain = Ceiling / peak
		for i := range out.Left {
			out.Left[i] = float32(float64(out.Left[i]) * out.Gain)
			out.Right[i] = float32(float64(out.Right[i]) * out.Gain)
		}
	}
	return out, nil
}

// EncodeWAV writes the render as a stereo 16-bit PCM WAV at Rate.
func (r Rendered) EncodeWAV() []byte {
	n := len(r.Left)
	data := make([]byte, 44+n*4)
	copy(data[0:], "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(36+n*4))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 2)
	binary.LittleEndian.PutUint32(data[24:], Rate)
	binary.LittleEndian.PutUint32(data[28:], Rate*4)
	binary.LittleEndian.PutUint16(data[32:], 4)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(n*4))
	pcm := func(v float32) uint16 {
		return uint16(int16(math.Round(math.Max(-1, math.Min(1, float64(v))) * 32767)))
	}
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint16(data[44+i*4:], pcm(r.Left[i]))
		binary.LittleEndian.PutUint16(data[46+i*4:], pcm(r.Right[i]))
	}
	return data
}

// Key identifies a render: the pattern, the grid it was laid on (its beats, to the millisecond), the length of the song and the bytes of the sounds it plays. The
// same key is the same audio, so a render with the key of the one on disk is not made again.
func Key(p config.Pattern, g Grid, seconds float64, soundSums map[string]string) string {
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode(p)
	beats := make([]int64, len(g.Beats))
	for i, b := range g.Beats {
		beats[i] = int64(math.Round(b * 1000))
	}
	_ = enc.Encode(struct {
		Beats   []int64
		BPM     int64
		Phase   int64
		Seconds int64
	}{beats, int64(math.Round(g.BPM * 1000)), int64(math.Round(g.Phase * 1000)), int64(math.Round(seconds * 1000))})
	names := make([]string, 0, len(soundSums))
	for k := range soundSums {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Fprintf(h, "%s=%s\n", k, soundSums[k])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Sum identifies a pattern as written (not its sounds or grid): a part rendered from another version of the pattern is stale.
func Sum(p config.Pattern) string {
	b, _ := json.Marshal(p)
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:8])
}
