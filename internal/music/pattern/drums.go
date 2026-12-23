package pattern

import (
	"math"
	"sort"

	"veritmo/internal/music/kit"
)

// drums.go: the grid of a song that has a drums part (task 4.1 of add-song-patterns measured the beat tracker of the song map against the kicks and snares of the
// drums of four songs: its beats were at chance level with them, and two songs came out at 2/3 of the tempo their drums play). The drums say where the beat is, so
// the grid is fitted to them: the tempo where their attacks line up best, the phase of that lattice, and bar 1 on the kick. A song without a drums part, or whose
// drums are too loose to fit, has the regular grid of its tracked beats (Regular).

// DrumHit is an attack of the drums part: when, whether it is a kick, and how much it counts.
type DrumHit struct {
	At     float64
	Kick   bool
	Weight float64
}

// The tempi tried, and the tempo a choice among equal ones is closest to.
const (
	DrumMinBPM  = 70
	DrumMaxBPM  = 180
	DrumPrefBPM = 120
	drumStep    = 0.02
	// DrumMinHits is how few attacks cannot say a tempo.
	DrumMinHits = 12
	// DrumMinStrength is how well the attacks must line up on the lattice (0 for none, 1 for all exactly on it; random is 1/sqrt(hits)), and DrumMinOverRandom how many
	// times above random.
	DrumMinStrength   = 0.3
	DrumMinOverRandom = 2.5
	// followHalf is how many beats on each side a beat looks at to follow a drift of the drums, and followTol how far from the lattice (of a beat) an attack still counts.
	followHalf = 8
	followTol  = 0.25
)

// DrumFit is what the fit found.
type DrumFit struct {
	BPM float64
	// Strength is the length of the mean of the attacks' phases on the lattice (0 to 1).
	Strength float64
	// Hits is how many attacks it was made from.
	Hits int
	// DownbeatBeat is which of the four beats of a bar (0 to 3, counted from the lattice's own phase) had most of the kicks, before bar 1 was put on it.
	DownbeatBeat int
}

// FitDrums fits a grid to the attacks of a song's drums over a song that lasts seconds. The tempo is where the attacks fall most alike within the beat, from 70 to 180
// BPM. hint is the tempo the beat tracker of the song map found (0 for none): a tracker takes a song at 2/3 or 3/2 of the tempo its drums play, or at half or double,
// so those are the only tempi tried near it (not, say, 3/4, where a song full of sixteenths lines up too), the tracker's own one kept unless another lines up
// at least a tenth better. Without a hint the best peak wins, and among the ones almost as good the one closest to 120 (a rigid beat lines up at its double too). The phase
// is where they fall; bar 1 starts at the beat of the bar that has most kick, the first one from the start of the song; and the beats follow a drift of the drums
// (a beat looks at the attacks within eight beats of it and moves to where they are, then the beats are smoothed). It answers false when the attacks are too few or too
// loose to say a tempo.
func FitDrums(hits []DrumHit, seconds float64, hint float64) (Grid, DrumFit, bool) {
	var hs []DrumHit
	for _, h := range hits {
		if h.Weight <= 0 {
			h.Weight = 1
		}
		hs = append(hs, h)
	}
	sort.Slice(hs, func(i, j int) bool { return hs[i].At < hs[j].At })
	if len(hs) < DrumMinHits || seconds <= 0 {
		return Grid{}, DrumFit{}, false
	}
	var total float64
	for _, h := range hs {
		total += h.Weight
	}
	// the tempo: the strength of the attacks' phases at each tempo
	n := int((DrumMaxBPM-DrumMinBPM)/drumStep) + 1
	strength := make([]float64, n)
	phase := make([]float64, n)
	best := 0.0
	for i := 0; i < n; i++ {
		bpm := DrumMinBPM + float64(i)*drumStep
		w := 2 * math.Pi * bpm / 60
		var sx, sy float64
		for _, h := range hs {
			s, c := math.Sincos(w * h.At)
			sx += h.Weight * c
			sy += h.Weight * s
		}
		strength[i] = math.Hypot(sx, sy) / total
		phase[i] = math.Atan2(sy, sx) // the attacks are at (phase / w) seconds modulo the beat
		best = math.Max(best, strength[i])
	}
	around := int(0.5 / drumStep)                         // a peak is the highest within half a BPM
	peakNear := func(centre float64) (idx int, ok bool) { // the strongest tempo within 2 % of centre
		lo := int(math.Ceil((centre*0.98 - DrumMinBPM) / drumStep))
		hi := int(math.Floor((centre*1.02 - DrumMinBPM) / drumStep))
		idx = -1
		for i := max(0, lo); i <= min(n-1, hi); i++ {
			if idx < 0 || strength[i] > strength[idx] {
				idx = i
			}
		}
		return idx, idx >= 0
	}
	chosen := -1
	if hint > 0 {
		hinted, hok := peakNear(hint)
		bestIdx := -1
		for _, ratio := range []float64{1, 1.5, 2.0 / 3, 2, 0.5} {
			if i, ok := peakNear(hint * ratio); ok && (bestIdx < 0 || strength[i] > strength[bestIdx]) {
				bestIdx = i
			}
		}
		switch {
		case bestIdx < 0:
		case hok && strength[hinted] >= 0.9*strength[bestIdx]:
			chosen = hinted
		default:
			chosen = bestIdx
		}
	}
	if chosen < 0 {
		dist := math.Inf(1)
		for i := 0; i < n; i++ {
			if strength[i] < 0.9*best {
				continue
			}
			peak := true
			for j := max(0, i-around); j <= min(n-1, i+around); j++ {
				if strength[j] > strength[i] {
					peak = false
					break
				}
			}
			if !peak {
				continue
			}
			if d := math.Abs(math.Log((DrumMinBPM + float64(i)*drumStep) / DrumPrefBPM)); d < dist {
				chosen, dist = i, d
			}
		}
	}
	if chosen < 0 {
		return Grid{}, DrumFit{}, false
	}
	bpm := DrumMinBPM + float64(chosen)*drumStep
	if strength[chosen] < DrumMinStrength || strength[chosen] < DrumMinOverRandom/math.Sqrt(float64(len(hs))) {
		return Grid{}, DrumFit{}, false // the attacks do not line up on a lattice at the tempo chosen: the drums are too loose
	}
	period := 60 / bpm
	p := phase[chosen] / (2 * math.Pi) * period // a beat is at p + k * period
	fit := DrumFit{BPM: round3(bpm), Strength: round3(strength[chosen]), Hits: len(hs)}

	// bar 1 on the kick: of the four beats of a bar, the one that has most of the kicks (the attacks if the kicks are too few)
	var kicks, all [4]float64
	var kickWeight float64
	for _, h := range hs {
		k := math.Round((h.At - p) / period)
		if math.Abs(h.At-p-k*period) > followTol*period {
			continue
		}
		b := ((int(k) % 4) + 4) % 4
		all[b] += h.Weight
		if h.Kick {
			kicks[b] += h.Weight
			kickWeight += h.Weight
		}
	}
	pick := all
	if kickWeight >= 3 {
		pick = kicks
	}
	m := 0
	for b := 1; b < 4; b++ {
		if pick[b] > pick[m] {
			m = b
		}
	}
	fit.DownbeatBeat = m
	d := p + float64(m)*period
	t0 := d - 4*period*math.Floor((d+0.1*period)/(4*period)) // the first downbeat from the start of the song (a hair before it counts as the start)

	// the beats, from the first downbeat to the end of the song, following a drift
	count := int(math.Ceil((seconds-t0)/period)) + 1
	beats := make([]float64, count)
	for i := range beats {
		beats[i] = t0 + float64(i)*period
	}
	for pass := 0; pass < 2; pass++ {
		// what the attacks near each beat say about where it is: their offset from it, summed per beat and then over the beats around
		sum := make([]float64, count+1) // prefix sums over the beats
		wsum := make([]float64, count+1)
		perSum := make([]float64, count)
		perW := make([]float64, count)
		for _, h := range hs {
			k := int(math.Round((h.At - t0) / period))
			if k < 0 || k >= count {
				continue
			}
			if r := h.At - beats[k]; math.Abs(r) <= followTol*period {
				perSum[k] += h.Weight * r
				perW[k] += h.Weight
			}
		}
		for k := 0; k < count; k++ {
			sum[k+1], wsum[k+1] = sum[k]+perSum[k], wsum[k]+perW[k]
		}
		corr := make([]float64, count)
		last := 0.0
		for i := 0; i < count; i++ {
			lo, hi := max(0, i-followHalf), min(count, i+followHalf+1)
			if w := wsum[hi] - wsum[lo]; w >= 4 {
				last = (sum[hi] - sum[lo]) / w
			}
			corr[i] = last // too few attacks around: it keeps where the beat before was moved to
		}
		for i := range beats {
			beats[i] += corr[i]
		}
	}
	return Grid{Beats: Smooth(beats), BPM: fit.BPM, Phase: round3(t0), Seconds: seconds, Kind: SourceDrums}, fit, true
}

// Regular is the steady grid that best fits the beats a tracker followed: a straight line through them by least squares, so the jitter from one beat to the next
// averages out. The first beat of the song is the first of bar 1 (nothing says which is the downbeat). It answers false for fewer than 8 beats.
func Regular(beats []float64, seconds float64) (Grid, bool) {
	n := len(beats)
	if n < 8 {
		return Grid{}, false
	}
	var sx, sy, sxx, sxy float64
	for i, b := range beats {
		x := float64(i)
		sx += x
		sy += b
		sxx += x * x
		sxy += x * b
	}
	m := float64(n)
	den := m*sxx - sx*sx
	if den == 0 {
		return Grid{}, false
	}
	slope := (m*sxy - sx*sy) / den
	if slope <= 0 {
		return Grid{}, false
	}
	return Grid{BPM: round3(60 / slope), Phase: round3((sy - slope*sx) / m), Seconds: seconds, Kind: SourceBPM}, true
}

// DrumHitsOf turns the hits cut from a drums part (kit.FromDrums) into the attacks FitDrums reads: the kicks and the snares, a kick counting half as much again (it is
// what bar 1 is put on, and what the low band of the mix agrees on).
func DrumHitsOf(cands []kit.Candidate) []DrumHit {
	var out []DrumHit
	for _, c := range cands {
		switch c.Kind {
		case kit.Kick:
			out = append(out, DrumHit{At: c.At, Kick: true, Weight: 1.5})
		case kit.Snare:
			out = append(out, DrumHit{At: c.At, Weight: 1})
		}
	}
	return out
}
