package depthfigure

// speed.go: a movement is slowed where the head crosses the picture faster than the model can draw a face. Seen in try-character-animation: going down
// to the ground with the head at up to 1.4 m/s across the picture the face came out smeared, and at up to 0.7 m/s it was sharp.

import (
	"math"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

// fastestHead is how fast the head may move across the picture, in metres a second. Coming nearer to the camera does not count.
const fastestHead = 0.7

// Slow stretches in time the parts of a movement in which the head goes faster than that: the same poses, given at the same fps, so the movement
// lasts longer. It faces the camera already (see Face).
func Slow(ps []skeleton.Pose, fps int) []skeleton.Pose {
	if len(ps) < 2 {
		return ps
	}
	span := max(fps/4, 1) // the speed is taken over a quarter of a second
	// each part is stretched as the fastest quarter of a second it is in
	speed := make([]float64, len(ps)-1)
	span = min(span, len(speed))
	for from := 0; from+span < len(ps); from++ {
		a, b := ps[from].P[skeleton.Head], ps[from+span].P[skeleton.Head]
		v := math.Hypot(b[0]-a[0], b[1]-a[1]) * float64(fps) / float64(span)
		for i := from; i < from+span; i++ {
			speed[i] = math.Max(speed[i], v)
		}
	}
	at := make([]float64, len(ps))
	for i, v := range speed {
		at[i+1] = at[i] + math.Max(1, v/fastestHead)
	}
	end := at[len(at)-1]
	if end <= float64(len(ps)-1)+1e-9 {
		return ps
	}
	out := make([]skeleton.Pose, int(end)+1)
	i := 0
	for k := range out {
		for i < len(ps)-2 && at[i+1] < float64(k) {
			i++
		}
		out[k] = between(ps[i], ps[i+1], math.Min(1, (float64(k)-at[i])/(at[i+1]-at[i])))
	}
	return out
}
