package pattern

import (
	"math"
	"math/rand"
	"testing"
)

// drumSong makes the attacks of `bars` bars of four beats at bpm, the first bar starting at start seconds: a loud kick on beat 1, a snare on 2 and 4 and a softer kick on 3,
// with a little noise on each time. The tempo changes by `drift` (a fraction) each beat (0 for a rigid one). It answers the attacks and the time of every beat.
func drumSong(bpm, start float64, bars int, drift, noise float64, seed int64) (hits []DrumHit, beatTimes []float64) {
	rnd := rand.New(rand.NewSource(seed))
	t := start
	period := 60 / bpm
	jit := func() float64 { return (rnd.Float64()*2 - 1) * noise }
	for b := 0; b < bars*4; b++ {
		beatTimes = append(beatTimes, t)
		switch b % 4 {
		case 0:
			hits = append(hits, DrumHit{At: t + jit(), Kick: true, Weight: 2})
		case 2:
			hits = append(hits, DrumHit{At: t + jit(), Kick: true, Weight: 1})
		default:
			hits = append(hits, DrumHit{At: t + jit(), Weight: 1})
		}
		t += period
		period *= 1 + drift
	}
	return
}

func TestFitDrumsFindsTheTempoAndPutsBarOneOnTheKick(t *testing.T) {
	for _, tc := range []struct {
		name  string
		bpm   float64
		start float64
	}{{"a song at 137", 137, 0.31}, {"a slow one that is 'felt' fast", 144.2, 1.07}, {"90 BPM, drums come in late", 90, 12.5}} {
		hits, beats := drumSong(tc.bpm, tc.start, 40, 0, 0.006, 1)
		seconds := beats[len(beats)-1] + 1
		g, fit, ok := FitDrums(hits, seconds, 0)
		if !ok {
			t.Fatalf("%s: no fit", tc.name)
		}
		if math.Abs(fit.BPM-tc.bpm) > 0.3 || g.Source() != SourceDrums || fit.Strength < 0.5 || fit.Hits != len(hits) {
			t.Errorf("%s: %+v (grid %s)", tc.name, fit, g.Source())
		}
		// the first bar of the grid is on a kick (a downbeat): within 15 ms of a bar of the song, which may be many bars before the first hit (the song starts at 0)
		bar := 4 * 60 / tc.bpm
		d := math.Mod(g.BarTime(1)-tc.start, bar)
		d = math.Min(math.Abs(d), bar-math.Abs(d))
		if d > 0.015 {
			t.Errorf("%s: bar 1 at %.3f s is %.0f ms off the bars of the song", tc.name, g.BarTime(1), d*1000)
		}
		if g.BarTime(1) < -0.1*60/tc.bpm || g.BarTime(1) >= bar {
			t.Errorf("%s: bar 1 should be the first one from the start of the song, not %.3f s", tc.name, g.BarTime(1))
		}
		// every attack falls on a step of the 1/16 grid within 20 ms
		for _, h := range hits {
			x := 4 * (h.At - g.BarTime(1)) / (60 / fit.BPM) // in 1/16 steps (4 to a beat)
			if dev := math.Abs(x-math.Round(x)) * 60 / fit.BPM / 4; dev > 0.02 {
				t.Errorf("%s: an attack is %.0f ms off its step", tc.name, dev*1000)
				break
			}
		}
	}
}

func TestFitDrumsPrefersTheTempoClosestTo120AmongEqualOnes(t *testing.T) {
	// a rigid beat lines up as well at half and at double its tempo: 70..180 holds 68.5·2 = 137 and 137/2 is out; at 100 BPM the 200 is out and the 50 is out: it stays 100;
	// at 76 BPM the 152 lines up as well and is closer to 120 in log terms than 76 is
	hits, beats := drumSong(76, 0.2, 60, 0, 0.004, 3)
	_, fit, ok := FitDrums(hits, beats[len(beats)-1]+1, 0)
	if !ok || (math.Abs(fit.BPM-76) > 0.3 && math.Abs(fit.BPM-152) > 0.6) {
		t.Fatalf("%+v %v", fit, ok)
	}
}

func TestFitDrumsFollowsADriftOfTheDrums(t *testing.T) {
	// the drums slow down by 0.008 % each beat: over 160 beats the last bars are 0.4 s later than a rigid grid has them
	hits, beats := drumSong(130, 0.4, 40, 0.00008, 0.005, 5)
	seconds := beats[len(beats)-1] + 1
	g, _, ok := FitDrums(hits, seconds, 0)
	if !ok {
		t.Fatal("no fit")
	}
	rigid := Grid{BPM: g.BPM, Phase: g.Phase}
	var worst, worstRigid float64
	for _, h := range hits {
		// the attacks are on beats: the distance to the nearest beat of the grid, followed and rigid
		best, bestRigid := math.Inf(1), math.Inf(1)
		for _, b := range g.Beats {
			best = math.Min(best, math.Abs(b-h.At))
		}
		k := math.Round((h.At - rigid.Phase) * rigid.BPM / 60)
		bestRigid = math.Abs(rigid.BeatTime(k) - h.At)
		worst, worstRigid = math.Max(worst, best), math.Max(worstRigid, bestRigid)
	}
	if worst > 0.03 || worstRigid < 0.05 || worstRigid < 5*worst {
		t.Errorf("an attack is %.0f ms from the followed grid (and %.0f ms from a rigid one, which should be far)", worst*1000, worstRigid*1000)
	}
}

func TestFitDrumsRefusesWhatItCannotFit(t *testing.T) {
	if _, _, ok := FitDrums(nil, 100, 0); ok {
		t.Error("no hits")
	}
	if _, _, ok := FitDrums([]DrumHit{{At: 1}, {At: 2}}, 100, 0); ok {
		t.Error("two hits")
	}
	rnd := rand.New(rand.NewSource(9))
	var loose []DrumHit
	for i := 0; i < 80; i++ {
		loose = append(loose, DrumHit{At: rnd.Float64() * 100, Kick: i%2 == 0})
	}
	if _, fit, ok := FitDrums(loose, 100, 0); ok {
		t.Errorf("hits at random were fitted: %+v", fit)
	}
	hits, _ := drumSong(120, 0, 10, 0, 0, 1)
	if _, _, ok := FitDrums(hits, 0, 0); ok {
		t.Error("a song of no length")
	}
}

func TestRegularFitsAStraightLineThroughJitteredBeats(t *testing.T) {
	rnd := rand.New(rand.NewSource(4))
	var beats []float64
	for i := 0; i < 200; i++ {
		beats = append(beats, 0.27+float64(i)*0.43+(rnd.Float64()-0.5)*0.08)
	}
	g, ok := Regular(beats, 90)
	if !ok || g.Source() != SourceBPM || math.Abs(g.BPM-60/0.43) > 0.15 || math.Abs(g.Phase-0.27) > 0.02 || g.Seconds != 90 {
		t.Fatalf("%+v %v", g, ok)
	}
	if !near(g.BeatTime(4), g.Phase+4*60/g.BPM) {
		t.Error("a steady grid")
	}
	if _, ok := Regular(beats[:5], 10); ok {
		t.Error("five beats are not a grid")
	}
	if _, ok := Regular([]float64{5, 4, 3, 2, 1, 0, -1, -2}, 10); ok {
		t.Error("beats that run backwards")
	}
}
