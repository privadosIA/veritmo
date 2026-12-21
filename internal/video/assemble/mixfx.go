package assemble

// mixfx.go: the effects of a clip of a music mix as ffmpeg filters (spec music-arranger, design D3). The order is fixed: high-pass, low-pass, equaliser,
// compressor, reverb, pan; they come before the clip's gain and fades. Every constant that shapes the sound is here and is part of the sound a mix key
// stands for: change one and bump mixGraphVersion in the pipeline.

import (
	"fmt"
	"math"
	"strings"

	"veritmo/internal/project/config"
)

// The fixed corners of the equaliser's shelves and the room the reverb makes.
const (
	eqLowShelfHz  = 120.0
	eqHighShelfHz = 6000.0
	roomMinRT60   = 0.3  // seconds of ringing at size 0
	roomSpanRT60  = 2.2  // added at size 1
	roomDampingHz = 5000 // the impulse response is low-passed: a room is not a hiss
	roomFadeIn    = 0.01 // seconds: the first sample of the noise is not a click
	roomSeedLeft  = 11   // fixed seeds: the same room on every run, a different one on each side
	roomSeedRight = 12
)

// round6 keeps the numbers of the graph short and the same on every machine.
func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func dbToLinear(db float64) float64 { return round6(math.Pow(10, db/20)) }

// clipFX is the filters of a clip's effects, split around the reverb (which needs its own branches): before it and after it.
type clipFX struct {
	pre, post []string
	reverb    *config.ClipReverb
}

// effectFilters returns the filters the effects of a clip need, in the fixed order. A clip with no effects gives an empty result.
func effectFilters(cl config.Clip) clipFX {
	e := cl.ResolvedEffects()
	var fx clipFX
	if e == nil {
		return fx
	}
	if e.Highpass != nil {
		fx.pre = append(fx.pre, "highpass=f="+num(*e.Highpass))
	}
	if e.Lowpass != nil {
		fx.pre = append(fx.pre, "lowpass=f="+num(*e.Lowpass))
	}
	if q := e.EQ; q != nil {
		if *q.Low != 0 {
			fx.pre = append(fx.pre, fmt.Sprintf("bass=g=%s:f=%s", num(*q.Low), num(eqLowShelfHz)))
		}
		if *q.Mid != 0 {
			fx.pre = append(fx.pre, fmt.Sprintf("equalizer=f=%s:t=q:w=1:g=%s", num(*q.MidFreq), num(*q.Mid)))
		}
		if *q.High != 0 {
			fx.pre = append(fx.pre, fmt.Sprintf("treble=g=%s:f=%s", num(*q.High), num(eqHighShelfHz)))
		}
	}
	if k := e.Compressor; k != nil {
		fx.pre = append(fx.pre, fmt.Sprintf("acompressor=threshold=%s:ratio=%s:attack=%s:release=%s:makeup=%s",
			num(dbToLinear(*k.Threshold)), num(*k.Ratio), num(*k.Attack), num(*k.Release), num(dbToLinear(*k.Makeup))))
	}
	fx.reverb = e.Reverb
	if e.Pan != nil && *e.Pan != 0 {
		// A balance with the clip's own level at the centre and on the side it is moved to: the other side follows a quarter sine, so a clip
		// moved to the left is as loud on the left as it was and fades from the right.
		theta := (*e.Pan + 1) * math.Pi / 4
		l := round6(math.Min(1, math.Sqrt2*math.Cos(theta)))
		r := round6(math.Min(1, math.Sqrt2*math.Sin(theta)))
		fx.post = append(fx.post, fmt.Sprintf("pan=stereo|c0=%s*c0|c1=%s*c1", num(l), num(r)))
	}
	return fx
}

// roomSeconds is how long the reverb rings (the time its tail takes to fall 60 dB) for a size from 0 to 1.
func roomSeconds(size float64) float64 { return round6(roomMinRT60 + roomSpanRT60*size) }

// reverbChains are the filter chains that make a clip's reverb out of the clip's chain so far, given as the label of its output, and give the label of the
// mixed result. The impulse response is white noise, a different one for each side, with an exponential decay and a damped top, made on the fly from
// fixed seeds: the same on every run, with no file shipped. The reverberated copy is brought to the level of the dry one (irnorm 2) and scaled by amount.
func reverbChains(n int, in string, r config.ClipReverb) (chains []string, out string) {
	t := num(roomSeconds(*r.Size))
	d, w, nl, nr, ir, wv, mixed := fmt.Sprintf("rd%d", n), fmt.Sprintf("rw%d", n), fmt.Sprintf("rnl%d", n), fmt.Sprintf("rnr%d", n),
		fmt.Sprintf("rir%d", n), fmt.Sprintf("rwv%d", n), fmt.Sprintf("rx%d", n)
	chains = []string{
		fmt.Sprintf("[%s]asplit=2[%s][%s]", in, d, w),
		fmt.Sprintf("anoisesrc=d=%s:c=white:r=%d:a=0.5:s=%d[%s]", t, mixdownRate, roomSeedLeft, nl),
		fmt.Sprintf("anoisesrc=d=%s:c=white:r=%d:a=0.5:s=%d[%s]", t, mixdownRate, roomSeedRight, nr),
		fmt.Sprintf("[%s][%s]amerge=inputs=2,aeval='val(0)*exp(-6.9078*t/%s)|val(1)*exp(-6.9078*t/%s)':c=stereo,lowpass=f=%d,afade=t=in:d=%s[%s]",
			nl, nr, t, t, roomDampingHz, num(roomFadeIn), ir),
		fmt.Sprintf("[%s][%s]afir=irnorm=2,volume=%s[%s]", w, ir, num(*r.Amount), wv),
		fmt.Sprintf("[%s][%s]amix=inputs=2:normalize=0:duration=first[%s]", d, wv, mixed),
	}
	return chains, mixed
}

// joinFilters is strings.Join with a comma, here to keep the callers short.
func joinFilters(f []string) string { return strings.Join(f, ",") }
