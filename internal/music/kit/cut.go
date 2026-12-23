package kit

import (
	"math"
	"math/cmplx"
	"sort"
)

// Limit is how a kind of hit is cut: it ends where its envelope falls FallDB under its peak, or at MaxSeconds, whichever comes first.
type Limit struct {
	FallDB     float64
	MaxSeconds float64
}

// LimitOf gives the cut of a kind (design D2 and "Decisions after listening"): a hat is stricter than the rest, because the tail of a hat is the noise
// of the model, and a snare cut from a song keeps no more than 0.8 s of its reverb.
func LimitOf(k Kind) Limit {
	switch k {
	case Kick:
		return Limit{40, 0.6}
	case Snare, Clap, Perc:
		return Limit{40, 0.8}
	case Hat:
		return Limit{30, 0.3}
	}
	return Limit{40, 1.0}
}

// The fade at the end of a hit and the loudness it is evened to.
const (
	FadeSeconds   = 0.03
	targetRMSdB   = -14.0 // the loudest 50 ms of the hit, unweighted (the nearest a one-shot allows to -14 LUFS short-term)
	peakCeilingDB = -1.0
	envelopeMs    = 5
)

func dbOf(v float64) float64 { return 20 * math.Log10(math.Max(v, 1e-9)) }

// envelope is the mean of |x| over ms milliseconds, centred.
func envelope(x []float32, ms int) []float64 {
	n := Rate * ms / 1000
	if n < 1 {
		n = 1
	}
	out := make([]float64, len(x))
	var sum float64
	half := n / 2
	// a sliding window over the absolute values
	abs := make([]float64, len(x))
	for i, v := range x {
		abs[i] = math.Abs(float64(v))
	}
	lo, hi := 0, 0 // window [lo,hi)
	for i := range x {
		wantLo, wantHi := i-half, i-half+n
		if wantLo < 0 {
			wantLo = 0
		}
		if wantHi > len(x) {
			wantHi = len(x)
		}
		for hi < wantHi {
			sum += abs[hi]
			hi++
		}
		for lo < wantLo {
			sum -= abs[lo]
			lo++
		}
		if hi > lo {
			out[i] = sum / float64(hi-lo)
		}
	}
	return out
}

func argmax(e []float64) int {
	best := 0
	for i, v := range e {
		if v > e[best] {
			best = i
		}
	}
	return best
}

// Cut takes the hit that starts a signal: from where the envelope rises over -40 dB of its peak to where it falls under FallDB (or MaxSeconds from the
// start), faded at the end and evened. It returns nil when there is no hit (silence, or less than MinHitSeconds).
func Cut(x []float32, k Kind) []float32 {
	if len(x) == 0 {
		return nil
	}
	e := envelope(x, envelopeMs)
	pk := argmax(e)
	if e[pk] <= 1e-5 {
		return nil
	}
	peak := dbOf(e[pk])
	start := pk
	for start > 0 && dbOf(e[start]) > peak-40 {
		start--
	}
	lim := LimitOf(k)
	end := pk
	for end < len(e)-1 && dbOf(e[end]) > peak-lim.FallDB {
		end++
	}
	if max := start + int(lim.MaxSeconds*Rate); end > max {
		end = max
	}
	if end >= len(x) {
		end = len(x) - 1
	}
	if float64(end-start)/Rate < MinHitSeconds {
		return nil
	}
	h := append([]float32(nil), x[start:end+1]...)
	Fade(h, FadeSeconds)
	return Even(h)
}

// Fade brings the last seconds of x down to silence in a straight line.
func Fade(x []float32, seconds float64) {
	n := int(seconds * Rate)
	if n > len(x)/2 {
		n = len(x) / 2
	}
	for i := 0; i < n; i++ {
		x[len(x)-1-i] *= float32(float64(i) / float64(n))
	}
}

// Even scales x so that its loudest 50 ms have an RMS of -14 dBFS, without a peak over -1 dBFS (a short hit with a high crest is held by the peak).
func Even(x []float32) []float32 {
	if len(x) == 0 {
		return x
	}
	win := Rate / 20
	if win > len(x) {
		win = len(x)
	}
	var sq, bestSq float64
	for i, v := range x {
		sq += float64(v) * float64(v)
		if i >= win {
			sq -= float64(x[i-win]) * float64(x[i-win])
		}
		if i >= win-1 && sq > bestSq {
			bestSq = sq
		}
	}
	if win == len(x) {
		bestSq = sq
	}
	rms := math.Sqrt(bestSq / float64(win))
	var peak float64
	for _, v := range x {
		peak = math.Max(peak, math.Abs(float64(v)))
	}
	if rms < 1e-7 || peak < 1e-7 {
		return x
	}
	gain := math.Min(dbOf(1)-dbOf(rms)+targetRMSdB, peakCeilingDB-dbOf(peak))
	g := float32(math.Pow(10, gain/20))
	out := make([]float32, len(x))
	for i, v := range x {
		out[i] = v * g
	}
	return out
}

// PeakDB is the highest sample of x in dBFS.
func PeakDB(x []float32) float64 {
	var p float64
	for _, v := range x {
		p = math.Max(p, math.Abs(float64(v)))
	}
	return dbOf(p)
}

// Hits counts the hits in a sound: the peaks of its envelope (10 ms) within 20 dB of the loudest, at least 100 ms apart, with a valley of 6 dB or more
// between two of them. A sound a model made for one hit is kept only when this is 1.
func Hits(x []float32) int {
	if len(x) == 0 {
		return 0
	}
	env := envelope(x, 10)
	e := make([]float64, len(env))
	top := math.Inf(-1)
	for i, v := range env {
		e[i] = dbOf(v)
		top = math.Max(top, e[i])
	}
	if top < -80 {
		return 0
	}
	var peaks []int
	for i := 1; i < len(e)-1; i++ {
		if e[i] >= e[i-1] && e[i] >= e[i+1] && e[i] > top-20 {
			peaks = append(peaks, i)
		}
	}
	var kept []int
	for _, i := range peaks {
		if n := len(kept); n > 0 {
			last := kept[n-1]
			if float64(i-last)/Rate < 0.1 || valleyDB(e, last, i) > math.Min(e[last], e[i])-6 {
				if e[i] > e[last] {
					kept[n-1] = i
				}
				continue
			}
		}
		kept = append(kept, i)
	}
	return len(kept)
}

func valleyDB(e []float64, a, b int) float64 {
	m := math.Inf(1)
	for i := a; i <= b; i++ {
		m = math.Min(m, e[i])
	}
	return m
}

// Class says what kind a hit is from the first 80 ms of its spectrum: a kick has more than half its energy under 150 Hz, a hat more than 45 % over 6 kHz,
// a snare is noisy between 150 Hz and the top. Bleed is the share of the energy outside the kind's band (the lower, the cleaner). ok is false when the
// hit is none of them.
func Class(h []float32) (k Kind, bleed float64, ok bool) {
	if n := Rate * 80 / 1000; len(h) > n {
		h = h[:n]
	}
	if len(h) < 512 {
		return Other, 0, false
	}
	n := 1
	for n < len(h) {
		n <<= 1
	}
	buf := make([]complex128, n)
	for i, v := range h {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(len(h)-1))
		buf[i] = complex(float64(v)*w, 0)
	}
	fft(buf)
	var tot, low, mid, up, hi, logSum, linSum float64
	var bins int
	for i := 1; i < n/2; i++ {
		f := float64(i) * Rate / float64(n)
		p := real(buf[i])*real(buf[i]) + imag(buf[i])*imag(buf[i])
		tot += p
		switch {
		case f < 150:
			low += p
		case f < 2000:
			mid += p
		case f <= 6000:
			up += p
		default:
			hi += p
		}
		if f > 200 && f < 12000 {
			logSum += math.Log(p + 1e-12)
			linSum += p
			bins++
		}
	}
	if tot <= 0 || bins == 0 {
		return Other, 0, false
	}
	low, mid, up, hi = low/tot, mid/tot, up/tot, hi/tot
	flat := math.Exp(logSum/float64(bins)) / (linSum/float64(bins) + 1e-12)
	switch {
	case low > 0.5:
		return Kick, 1 - low, true
	case hi > 0.45:
		return Hat, 1 - hi, true
	case mid+up+hi > 0.55 && mid > 0.2 && flat > 0.02:
		return Snare, low + hi*0.5, true
	}
	return Other, 0, false
}

// Candidate is a hit cut from the drums of a song.
type Candidate struct {
	At      float64 // seconds into the part
	Kind    Kind
	Bleed   float64
	PeakDB  float64
	Samples []float32
}

// OnsetsPerBand finds where the hits begin: the spectral flux (1024-sample frames, hop 256) is taken below and over 6 kHz, and the perBand strongest peaks
// of each band, at least 60 ms apart, are the onsets. Taking them by band keeps the quiet hats from being crowded out by the kicks and the snares.
func OnsetsPerBand(x []float32, perBand int) []float64 {
	const frame, hop = 1024, 256
	if len(x) < frame*2 || perBand < 1 {
		return nil
	}
	split := 6000 * frame / Rate
	var lowFlux, highFlux []float64
	prev := make([]float64, frame/2)
	buf := make([]complex128, frame)
	win := make([]float64, frame)
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(frame-1))
	}
	first := true
	for s := 0; s+frame <= len(x); s += hop {
		for i := 0; i < frame; i++ {
			buf[i] = complex(float64(x[s+i])*win[i], 0)
		}
		fft(buf)
		var lo, hi float64
		for b := 1; b < frame/2; b++ {
			m := cmplx.Abs(buf[b])
			if !first {
				if d := m - prev[b]; d > 0 {
					if b < split {
						lo += d
					} else {
						hi += d
					}
				}
			}
			prev[b] = m
		}
		first = false
		lowFlux = append(lowFlux, lo)
		highFlux = append(highFlux, hi)
	}
	var all []float64
	all = append(all, picks(lowFlux, perBand, hop)...)
	all = append(all, picks(highFlux, perBand, hop)...)
	sort.Float64s(all)
	// two bands can find the same hit: one within 30 ms of the last is the same one
	out := all[:0]
	for _, t := range all {
		if n := len(out); n > 0 && t-out[n-1] < 0.03 {
			continue
		}
		out = append(out, t)
	}
	return out
}

func picks(flux []float64, top, hop int) []float64 {
	if len(flux) < 3 {
		return nil
	}
	sorted := append([]float64(nil), flux...)
	sort.Float64s(sorted)
	median, max := sorted[len(sorted)/2], sorted[len(sorted)-1]
	if max <= 0 {
		return nil
	}
	thr := math.Max(median*4, max*0.08)
	var idx []int
	for i := 1; i < len(flux)-1; i++ {
		if flux[i] >= thr && flux[i] >= flux[i-1] && flux[i] >= flux[i+1] {
			if n := len(idx); n > 0 && float64(i-idx[n-1])*float64(hop)/Rate < 0.06 {
				if flux[i] > flux[idx[n-1]] {
					idx[n-1] = i
				}
				continue
			}
			idx = append(idx, i)
		}
	}
	sort.SliceStable(idx, func(a, b int) bool { return flux[idx[a]] > flux[idx[b]] })
	if len(idx) > top {
		idx = idx[:top]
	}
	out := make([]float64, len(idx))
	for i, v := range idx {
		out[i] = float64(v*hop) / Rate
	}
	return out
}

// FromDrums cuts the drums of a song at its onsets and classes every hit; a hit runs from its onset to the next one (at most 2 s) and is then cut as its
// own kind asks. Hits that are none of the three kinds, or are quieter than -30 dBFS, are left out.
func FromDrums(x []float32, perBand int) []Candidate {
	var out []Candidate
	ons := OnsetsPerBand(x, perBand)
	for i, t := range ons {
		end := float64(len(x)) / Rate
		if i+1 < len(ons) && ons[i+1] < end {
			end = ons[i+1]
		}
		if end > t+2 {
			end = t + 2
		}
		a, b := int(math.Max(0, t-0.005)*Rate), int(end*Rate)
		if b > len(x) {
			b = len(x)
		}
		if b-a < int(MinHitSeconds*Rate) {
			continue
		}
		raw := Cut(x[a:b], Other)
		if raw == nil {
			continue
		}
		k, bleed, ok := Class(raw)
		if !ok {
			continue
		}
		h := Cut(x[a:b], k)
		if h == nil || PeakDB(x[a:b]) < -30 {
			continue
		}
		out = append(out, Candidate{At: t, Kind: k, Bleed: bleed, PeakDB: PeakDB(x[a:b]), Samples: h})
	}
	return out
}

// Cleanest keeps, of each kind, the candidate with the least bleed.
func Cleanest(c []Candidate) map[Kind]Candidate {
	best := map[Kind]Candidate{}
	for _, v := range c {
		if b, ok := best[v.Kind]; !ok || v.Bleed < b.Bleed {
			best[v.Kind] = v
		}
	}
	return best
}

// fft is an in-place radix-2 transform; len(a) is a power of two.
func fft(a []complex128) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for l := 2; l <= n; l <<= 1 {
		ang := -2 * math.Pi / float64(l)
		wl := complex(math.Cos(ang), math.Sin(ang))
		for i := 0; i < n; i += l {
			w := complex(1, 0)
			for j := 0; j < l/2; j++ {
				u, v := a[i+j], a[i+j+l/2]*w
				a[i+j], a[i+j+l/2] = u+v, u-v
				w *= wl
			}
		}
	}
}
