package pattern

// refine.go: the beats a tracker follows in a whole song are good for where the music is going but not for laying a drum pattern on it. Measured on four songs
// (task 4.1, design.md): the followed beats jitter by up to 10 % from one beat to the next (0.39 s to 0.48 s in a song whose drums keep 136.9 BPM), which would make a
// pattern swing. Smooth fits a straight line over a few bars around each beat: the jitter goes (0.425 s to 0.443 s in that song) and the drift of a song that really
// changes pace stays.

// SmoothHalf is how many beats on each side a beat is fitted over (17 beats: four bars).
const SmoothHalf = 8

// Smooth gives each beat the time a straight line fitted (by least squares) over the beats around it says, SmoothHalf on each side; at the ends the window is
// as wide as it can be on one side. Jitter from one beat to the next goes; a tempo that changes over several bars stays.
func Smooth(beats []float64) []float64 {
	n := len(beats)
	out := make([]float64, n)
	for i := range beats {
		lo, hi := i-SmoothHalf, i+SmoothHalf
		if lo < 0 {
			lo, hi = 0, min(n-1, 2*SmoothHalf)
		}
		if hi > n-1 {
			lo, hi = max(0, n-1-2*SmoothHalf), n-1
		}
		var sx, sy, sxx, sxy float64
		m := float64(hi - lo + 1)
		for j := lo; j <= hi; j++ {
			x := float64(j - i)
			sx += x
			sy += beats[j]
			sxx += x * x
			sxy += x * beats[j]
		}
		den := m*sxx - sx*sx
		if m < 3 || den == 0 {
			out[i] = beats[i]
			continue
		}
		slope := (m*sxy - sx*sy) / den
		out[i] = (sy - slope*sx) / m // the fitted line at x = 0 (this beat)
	}
	return out
}
