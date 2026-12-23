package pattern

import (
	"math"
	"math/rand"
	"testing"
)

func TestSmoothRemovesJitterAndKeepsTheDrift(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	var truth, noisy []float64
	t0 := 0.0
	for i := 0; i < 200; i++ {
		truth = append(truth, t0)
		noisy = append(noisy, t0+(rnd.Float64()-0.5)*0.08) // up to 40 ms of error on a 0.5 s beat
		if i < 100 {
			t0 += 0.5
		} else {
			t0 += 0.5 - float64(i-100)*0.0003 // from beat 100 it speeds up: the interval goes from 0.5 s to 0.47 s
		}
	}
	s := Smooth(noisy)
	var errNoisy, errSmooth float64
	for i := range truth {
		errNoisy += math.Abs(noisy[i] - truth[i])
		errSmooth += math.Abs(s[i] - truth[i])
	}
	if errSmooth > errNoisy/3 {
		t.Errorf("the error went from %.1f ms to %.1f ms a beat: not smoothed enough", errNoisy/200*1000, errSmooth/200*1000)
	}
	// the drift is followed: the last beat is within 30 ms of where it really is
	if d := math.Abs(s[199] - truth[199]); d > 0.03 {
		t.Errorf("the end of the drift is %.0f ms off", d*1000)
	}
	// few beats and the ends are fine
	if got := Smooth([]float64{0, 0.5}); len(got) != 2 || math.Abs(got[0]) > 1e-9 || math.Abs(got[1]-0.5) > 1e-9 {
		t.Errorf("two beats: %v", got)
	}
	if len(Smooth(nil)) != 0 {
		t.Error("none")
	}
}
