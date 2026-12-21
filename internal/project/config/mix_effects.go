package config

import "strconv"

// mix_effects.go: the effects a clip of a mix may carry (spec music-arranger, design D3). They are optional and validated in range; a clip that carries
// none renders, and is keyed, exactly as before they existed.

// The ranges, in the units the YAML uses.
const (
	MinEQGain       = -24.0 // dB
	MaxEQGain       = 24.0
	MinEQMidFreq    = 100.0 // Hz
	MaxEQMidFreq    = 8000.0
	MinCompThresh   = -60.0 // dB
	MaxCompThresh   = 0.0
	MinCompRatio    = 1.0
	MaxCompRatio    = 20.0
	MinCompAttack   = 0.1 // ms
	MaxCompAttack   = 200.0
	MinCompRelease  = 10.0 // ms
	MaxCompRelease  = 2000.0
	MinCompMakeup   = 0.0 // dB
	MaxCompMakeup   = 24.0
	MinCutoff       = 20.0 // Hz
	MaxCutoff       = 20000.0
	MaxPan          = 1.0
	DefaultMidFreq  = 1000.0
	DefaultThresh   = -18.0
	DefaultRatio    = 3.0
	DefaultAttack   = 20.0
	DefaultRelease  = 250.0
	DefaultAmount   = 0.3
	DefaultRoomSize = 0.5
)

// ClipEQ is a three-band equaliser: a low shelf and a high shelf at fixed frequencies and a peaking band at MidFreq, each a gain in dB (0 leaves the band).
type ClipEQ struct {
	Low     *float64 `yaml:"low,omitempty" json:"low,omitempty"`
	Mid     *float64 `yaml:"mid,omitempty" json:"mid,omitempty"`
	High    *float64 `yaml:"high,omitempty" json:"high,omitempty"`
	MidFreq *float64 `yaml:"mid_freq,omitempty" json:"mid_freq,omitempty"`
}

// ClipCompressor is a downward compressor: threshold in dB, ratio, attack and release in ms and make-up gain in dB.
type ClipCompressor struct {
	Threshold *float64 `yaml:"threshold,omitempty" json:"threshold,omitempty"`
	Ratio     *float64 `yaml:"ratio,omitempty" json:"ratio,omitempty"`
	Attack    *float64 `yaml:"attack,omitempty" json:"attack,omitempty"`
	Release   *float64 `yaml:"release,omitempty" json:"release,omitempty"`
	Makeup    *float64 `yaml:"makeup,omitempty" json:"makeup,omitempty"`
}

// ClipReverb is a room: Amount (0 to 1) is how much of the reverberated sound is mixed in and Size (0 to 1) how long it rings.
type ClipReverb struct {
	Amount *float64 `yaml:"amount,omitempty" json:"amount,omitempty"`
	Size   *float64 `yaml:"size,omitempty" json:"size,omitempty"`
}

// ClipEffects is a clip's effects with every setting filled in: what is rendered and what the cache key of the mix holds. It is nil for a clip with none.
type ClipEffects struct {
	Highpass   *float64        `json:"highpass,omitempty"`
	Lowpass    *float64        `json:"lowpass,omitempty"`
	EQ         *ClipEQ         `json:"eq,omitempty"`
	Compressor *ClipCompressor `json:"compressor,omitempty"`
	Reverb     *ClipReverb     `json:"reverb,omitempty"`
	Pan        *float64        `json:"pan,omitempty"`
}

func fnum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func ptr(v float64) *float64 { return &v }

func orDefault(p *float64, d float64) *float64 {
	if p == nil {
		return ptr(d)
	}
	return ptr(*p)
}

// HasEffects says whether the clip carries any effect.
func (c Clip) HasEffects() bool {
	return c.Highpass != nil || c.Lowpass != nil || c.EQ != nil || c.Compressor != nil || c.Reverb != nil || c.Pan != nil
}

// ResolvedEffects is the clip's effects with the defaults filled in, or nil when it carries none.
func (c Clip) ResolvedEffects() *ClipEffects {
	if !c.HasEffects() {
		return nil
	}
	e := &ClipEffects{}
	if c.Highpass != nil {
		e.Highpass = ptr(*c.Highpass)
	}
	if c.Lowpass != nil {
		e.Lowpass = ptr(*c.Lowpass)
	}
	if q := c.EQ; q != nil {
		e.EQ = &ClipEQ{Low: orDefault(q.Low, 0), Mid: orDefault(q.Mid, 0), High: orDefault(q.High, 0), MidFreq: orDefault(q.MidFreq, DefaultMidFreq)}
	}
	if k := c.Compressor; k != nil {
		e.Compressor = &ClipCompressor{Threshold: orDefault(k.Threshold, DefaultThresh), Ratio: orDefault(k.Ratio, DefaultRatio),
			Attack: orDefault(k.Attack, DefaultAttack), Release: orDefault(k.Release, DefaultRelease), Makeup: orDefault(k.Makeup, 0)}
	}
	if r := c.Reverb; r != nil {
		e.Reverb = &ClipReverb{Amount: orDefault(r.Amount, DefaultAmount), Size: orDefault(r.Size, DefaultRoomSize)}
	}
	if c.Pan != nil {
		e.Pan = ptr(*c.Pan)
	}
	return e
}

// validateEffects returns the problems of the clip's effects, each naming the field.
func validateEffects(cl Clip) []string {
	var bad []string
	rng := func(name string, p *float64, lo, hi float64, unit string) {
		if p != nil && (*p < lo || *p > hi) {
			bad = append(bad, name+" must be between "+fnum(lo)+" and "+fnum(hi)+unit+", got "+fnum(*p))
		}
	}
	rng("highpass", cl.Highpass, MinCutoff, MaxCutoff, " Hz")
	rng("lowpass", cl.Lowpass, MinCutoff, MaxCutoff, " Hz")
	if cl.Highpass != nil && cl.Lowpass != nil && *cl.Highpass >= *cl.Lowpass {
		bad = append(bad, "highpass ("+fnum(*cl.Highpass)+" Hz) must be below lowpass ("+fnum(*cl.Lowpass)+" Hz)")
	}
	if q := cl.EQ; q != nil {
		rng("eq.low", q.Low, MinEQGain, MaxEQGain, " dB")
		rng("eq.mid", q.Mid, MinEQGain, MaxEQGain, " dB")
		rng("eq.high", q.High, MinEQGain, MaxEQGain, " dB")
		rng("eq.mid_freq", q.MidFreq, MinEQMidFreq, MaxEQMidFreq, " Hz")
	}
	if k := cl.Compressor; k != nil {
		rng("compressor.threshold", k.Threshold, MinCompThresh, MaxCompThresh, " dB")
		rng("compressor.ratio", k.Ratio, MinCompRatio, MaxCompRatio, "")
		rng("compressor.attack", k.Attack, MinCompAttack, MaxCompAttack, " ms")
		rng("compressor.release", k.Release, MinCompRelease, MaxCompRelease, " ms")
		rng("compressor.makeup", k.Makeup, MinCompMakeup, MaxCompMakeup, " dB")
	}
	if r := cl.Reverb; r != nil {
		rng("reverb.amount", r.Amount, 0, 1, "")
		rng("reverb.size", r.Size, 0, 1, "")
	}
	rng("pan", cl.Pan, -MaxPan, MaxPan, "")
	return bad
}
