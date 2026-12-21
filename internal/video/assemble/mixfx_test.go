package assemble

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

const fxBase = "[0:a]atrim=start=0:end=10,asetpts=PTS-STARTPTS,aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo"

func fxGraph(t *testing.T, cl config.Clip) string {
	t.Helper()
	cl.Track = "voz"
	plan, err := BuildMixdown([]MixdownInput{{Path: "out/voz.mp3", Duration: 10, Clip: cl}}, "out/m.mp3", config.MusicFormatMP3)
	if err != nil {
		t.Fatal(err)
	}
	return graphOf(t, plan)
}

const fxEnd = ";[c0]anull,alimiter=limit=0.95:level=disabled[out]"

// A clip with no effect keeps the graph it always had (the golden of TestBuildMixdownGoldenLayers is the same fact for two clips).
func TestClipEffects_NoEffectLeavesTheGraphAsItWas(t *testing.T) {
	want := fxBase + "[c0]" + fxEnd
	if got := fxGraph(t, config.Clip{}); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if fx := effectFilters(config.Clip{}); fx.pre != nil || fx.post != nil || fx.reverb != nil {
		t.Fatalf("a clip with no effect has no filters: %+v", fx)
	}
}

func TestClipEffects_TheGraphOfEachEffect(t *testing.T) {
	for _, tc := range []struct {
		name string
		clip config.Clip
		want string // what comes between the first four steps and the end of the clip's chain
	}{
		{"highpass", config.Clip{Highpass: f(120)}, ",highpass=f=120"},
		{"lowpass", config.Clip{Lowpass: f(9000)}, ",lowpass=f=9000"},
		{"eq", config.Clip{EQ: &config.ClipEQ{Low: f(-3), Mid: f(2.5), High: f(3), MidFreq: f(2000)}},
			",bass=g=-3:f=120,equalizer=f=2000:t=q:w=1:g=2.5,treble=g=3:f=6000"},
		{"eq with the middle frequency by default", config.Clip{EQ: &config.ClipEQ{Mid: f(4)}}, ",equalizer=f=1000:t=q:w=1:g=4"},
		{"an eq that changes nothing adds no filter", config.Clip{EQ: &config.ClipEQ{}}, ""},
		{"compressor", config.Clip{Compressor: &config.ClipCompressor{Threshold: f(-18), Ratio: f(3), Attack: f(10), Release: f(100), Makeup: f(6)}},
			",acompressor=threshold=0.125893:ratio=3:attack=10:release=100:makeup=1.995262"},
		{"compressor by default", config.Clip{Compressor: &config.ClipCompressor{}},
			",acompressor=threshold=0.125893:ratio=3:attack=20:release=250:makeup=1"},
		{"pan to the left", config.Clip{Pan: f(-0.4)}, ",pan=stereo|c0=1*c0|c1=0.64204*c1"},
		{"pan to the right", config.Clip{Pan: f(1)}, ",pan=stereo|c0=0*c0|c1=1*c1"},
		{"pan in the centre is no filter", config.Clip{Pan: f(0)}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := fxBase + tc.want + "[c0]" + fxEnd
			if got := fxGraph(t, tc.clip); got != want {
				t.Fatalf("got  %s\nwant %s", got, want)
			}
		})
	}
}

func TestClipEffects_TheReverbBranchesAndComesBackToOneStream(t *testing.T) {
	got := fxGraph(t, config.Clip{Reverb: &config.ClipReverb{Amount: f(0.4), Size: f(0.5)}})
	want := fxBase + "[rp0];" +
		"[rp0]asplit=2[rd0][rw0];" +
		"anoisesrc=d=1.4:c=white:r=44100:a=0.5:s=11[rnl0];" +
		"anoisesrc=d=1.4:c=white:r=44100:a=0.5:s=12[rnr0];" +
		"[rnl0][rnr0]amerge=inputs=2,aeval='val(0)*exp(-6.9078*t/1.4)|val(1)*exp(-6.9078*t/1.4)':c=stereo,lowpass=f=5000,afade=t=in:d=0.01[rir0];" +
		"[rw0][rir0]afir=irnorm=2,volume=0.4[rwv0];" +
		"[rd0][rwv0]amix=inputs=2:normalize=0:duration=first[rx0];" +
		"[rx0]anull[c0]" + fxEnd
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	// the room rings from 0.3 s (size 0) to 2.5 s (size 1)
	if roomSeconds(0) != 0.3 || roomSeconds(1) != 2.5 {
		t.Errorf("room = %v .. %v", roomSeconds(0), roomSeconds(1))
	}
}

// The order is fixed whatever the order the YAML wrote them in (there is no order in a struct): highpass, lowpass, eq, compressor, reverb, pan, and
// all of them before the gain, the fades and the delay.
func TestClipEffects_TheOrderIsFixedAndComesBeforeGainAndFades(t *testing.T) {
	g := fxGraph(t, config.Clip{
		Pan: f(-1), Reverb: &config.ClipReverb{}, Compressor: &config.ClipCompressor{}, EQ: &config.ClipEQ{Mid: f(3)}, Lowpass: f(8000), Highpass: f(100),
		Gain: f(0.5), FadeIn: f(1), Start: f(2),
	})
	var last int
	for _, part := range []string{"highpass=", "lowpass=", "equalizer=", "acompressor=", "afir=", "pan=stereo", "afade=t=in:st=0", "volume=0.5", "adelay="} {
		i := strings.Index(g, part)
		if i < 0 {
			t.Fatalf("%q is not in the graph: %s", part, g)
		}
		if i < last {
			t.Fatalf("%q is out of order in: %s", part, g)
		}
		last = i
	}
}

// --- real ffmpeg ------------------------------------------------------------

func needFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
}

// renderClip renders one clip of a file through the real graph to a wav and gives its path.
func renderClip(t *testing.T, dir, src string, seconds float64, cl config.Clip, out string) string {
	t.Helper()
	cl.File = filepath.Base(src)
	plan, err := BuildMixdown([]MixdownInput{{Path: src, Duration: seconds, Clip: cl}}, filepath.Join(dir, out), config.MusicFormatWAV)
	if err != nil {
		t.Fatal(err)
	}
	if o, err := exec.Command("ffmpeg", plan.Args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, o)
	}
	return filepath.Join(dir, out)
}

// channelPeakDB is the peak level (dBFS) of one channel (0 left, 1 right) of a file.
func channelPeakDB(t *testing.T, dir, path string, ch int) float64 {
	t.Helper()
	mono := filepath.Join(dir, "ch"+strconv.Itoa(ch)+"-"+filepath.Base(path))
	if o, err := exec.Command("ffmpeg", "-y", "-v", "error", "-i", path, "-af", "pan=mono|c0=c"+strconv.Itoa(ch), mono).CombinedOutput(); err != nil {
		t.Fatalf("pan: %v %s", err, o)
	}
	return peakDB(t, mono, 0, 100)
}

func TestClipEffectsWithRealFFmpeg_EachOneDoesWhatItSays(t *testing.T) {
	needFFmpeg(t)
	dir := t.TempDir()
	low := tone(t, dir, "low.wav", 80, 2, 0.5)
	high := tone(t, dir, "high.wav", 5000, 2, 0.5)
	loud := tone(t, dir, "loud.wav", 440, 2, 0.9)
	base := func(src string) float64 {
		return peakDB(t, renderClip(t, dir, src, 2, config.Clip{}, "base-"+filepath.Base(src)), 0.5, 1.5)
	}

	t.Run("highpass takes the low tone away and keeps the high one", func(t *testing.T) {
		cut := peakDB(t, renderClip(t, dir, low, 2, config.Clip{Highpass: f(1000)}, "hp-low.wav"), 0.5, 1.5)
		if base(low)-cut < 30 {
			t.Errorf("80 Hz through a high-pass at 1 kHz: %.1f dB, was %.1f", cut, base(low))
		}
		kept := peakDB(t, renderClip(t, dir, high, 2, config.Clip{Highpass: f(1000)}, "hp-high.wav"), 0.5, 1.5)
		if math.Abs(kept-base(high)) > 1 {
			t.Errorf("5 kHz through a high-pass at 1 kHz changed by %.1f dB", kept-base(high))
		}
	})
	t.Run("lowpass takes the high tone away", func(t *testing.T) {
		cut := peakDB(t, renderClip(t, dir, high, 2, config.Clip{Lowpass: f(500)}, "lp-high.wav"), 0.5, 1.5)
		if base(high)-cut < 30 {
			t.Errorf("5 kHz through a low-pass at 500 Hz: %.1f dB, was %.1f", cut, base(high))
		}
	})
	t.Run("eq moves the band it names", func(t *testing.T) {
		// the shelves sit at 120 Hz and 6 kHz: tones well inside each of them
		top := tone(t, dir, "top.wav", 10000, 2, 0.3)
		sub := tone(t, dir, "sub.wav", 50, 2, 0.3)
		up := peakDB(t, renderClip(t, dir, top, 2, config.Clip{EQ: &config.ClipEQ{High: f(6)}}, "eq-up.wav"), 0.5, 1.5)
		if d := up - base(top); d < 4.5 || d > 7 {
			t.Errorf("+6 dB on the high shelf moved a 10 kHz tone by %.1f dB", d)
		}
		down := peakDB(t, renderClip(t, dir, sub, 2, config.Clip{EQ: &config.ClipEQ{Low: f(-9)}}, "eq-low.wav"), 0.5, 1.5)
		if d := down - base(sub); d > -6.5 || d < -10.5 {
			t.Errorf("-9 dB on the low shelf moved a 50 Hz tone by %.1f dB", d)
		}
		other := peakDB(t, renderClip(t, dir, high, 2, config.Clip{EQ: &config.ClipEQ{Low: f(-12)}}, "eq-other.wav"), 0.5, 1.5)
		if math.Abs(other-base(high)) > 1 {
			t.Errorf("the low shelf moved a 5 kHz tone by %.1f dB", other-base(high))
		}
		mid := tone(t, dir, "mid.wav", 2000, 2, 0.3)
		m := peakDB(t, renderClip(t, dir, mid, 2, config.Clip{EQ: &config.ClipEQ{Mid: f(6), MidFreq: f(2000)}}, "eq-mid.wav"), 0.5, 1.5)
		if d := m - base(mid); d < 5 || d > 7 {
			t.Errorf("+6 dB at 2 kHz moved a 2 kHz tone by %.1f dB", d)
		}
	})
	t.Run("compressor lowers a loud tone", func(t *testing.T) {
		c := peakDB(t, renderClip(t, dir, loud, 2, config.Clip{Compressor: &config.ClipCompressor{Threshold: f(-30), Ratio: f(8), Attack: f(1), Release: f(50)}}, "comp.wav"), 1, 1.8)
		if base(loud)-c < 6 {
			t.Errorf("a tone at %.1f dB through -30 dB, 8:1 came out at %.1f dB", base(loud), c)
		}
	})
	t.Run("pan sends the sound to one side", func(t *testing.T) {
		out := renderClip(t, dir, loud, 2, config.Clip{Pan: f(-1)}, "pan-left.wav")
		l, r := channelPeakDB(t, dir, out, 0), channelPeakDB(t, dir, out, 1)
		if r > -60 || math.Abs(l-base(loud)) > 1 {
			t.Errorf("pan -1: left %.1f dB (was %.1f), right %.1f dB", l, base(loud), r)
		}
		mid := renderClip(t, dir, loud, 2, config.Clip{Pan: f(0.4)}, "pan-right.wav")
		l, r = channelPeakDB(t, dir, mid, 0), channelPeakDB(t, dir, mid, 1)
		if r < l+2 || math.Abs(r-base(loud)) > 1 {
			t.Errorf("pan 0.4: left %.1f dB, right %.1f dB (was %.1f)", l, r, base(loud))
		}
	})
}

// A burst and then silence: with the reverb there is a tail where there was none, it rings longer in a bigger room, and nothing is added when amount is 0.
func TestClipEffectsWithRealFFmpeg_TheReverbRingsAndIsTheSameEveryTime(t *testing.T) {
	needFFmpeg(t)
	dir := t.TempDir()
	burst := filepath.Join(dir, "burst.wav")
	if o, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=0.3:sample_rate=44100,volume=4,apad=whole_dur=4", "-ac", "2", burst).CombinedOutput(); err != nil {
		t.Fatalf("burst: %v %s", err, o)
	}
	room := func(amount, size float64, out string) string {
		return renderClip(t, dir, burst, 4, config.Clip{Reverb: &config.ClipReverb{Amount: f(amount), Size: f(size)}}, out)
	}
	dry := renderClip(t, dir, burst, 4, config.Clip{}, "dry.wav")
	small, big := room(0.8, 0.1, "small.wav"), room(0.8, 1, "big.wav")
	tail := func(p string, from, to float64) float64 { return peakDB(t, p, from, to) }

	if d := tail(dry, 0.6, 3.9); d > -80 {
		t.Fatalf("the burst's silence is not silent: %.1f dB", d)
	}
	if s := tail(small, 0.4, 0.55); s < -40 {
		t.Errorf("a small room has no tail right after the burst: %.1f dB", s)
	}
	if b := tail(big, 1.5, 2.0); b < -50 {
		t.Errorf("a big room has no tail 1.5 s after the burst: %.1f dB", b)
	}
	if s, b := tail(small, 1.5, 2.0), tail(big, 1.5, 2.0); b < s+10 {
		t.Errorf("a big room must ring longer than a small one at 1.5 s: small %.1f dB, big %.1f dB", s, b)
	}
	if z := tail(room(0, 0.5, "zero.wav"), 0.6, 3.9); z > -80 {
		t.Errorf("amount 0 must add nothing: %.1f dB", z)
	}
	// the burst itself stays at its level: the dry sound is kept
	if d, w := peakDB(t, dry, 0, 0.3), peakDB(t, big, 0, 0.3); w < d-1 {
		t.Errorf("the dry sound was lost: %.1f dB, %.1f dB with the reverb", d, w)
	}
	// the same room every time: byte for byte
	a, _ := os.ReadFile(big)
	again := room(0.8, 1, "big2.wav")
	b, _ := os.ReadFile(again)
	if !bytes.Equal(a, b) {
		t.Error("the reverb of the same clip must be identical on every run")
	}
}

// Every effect together is a graph ffmpeg accepts, and the clip keeps its length.
func TestClipEffectsWithRealFFmpeg_AllTogetherInAMix(t *testing.T) {
	needFFmpeg(t)
	dir := t.TempDir()
	voz := tone(t, dir, "voz.wav", 300, 3, 0.6)
	base := tone(t, dir, "base.wav", 110, 5, 0.4)
	plan, err := BuildMixdown([]MixdownInput{
		{Path: base, Duration: 5, Clip: config.Clip{Track: "base", Reverb: &config.ClipReverb{}}},
		{Path: voz, Duration: 3, Clip: config.Clip{
			File: "voz.wav", Start: f(1), Gain: f(0.8), FadeIn: f(0.2), FadeOut: f(0.5), Highpass: f(80), Lowpass: f(12000),
			EQ: &config.ClipEQ{High: f(3), MidFreq: f(2500), Mid: f(-2)}, Compressor: &config.ClipCompressor{},
			Reverb: &config.ClipReverb{Amount: f(0.5), Size: f(0.8)}, Pan: f(-0.4),
		}},
	}, filepath.Join(dir, "all.wav"), config.MusicFormatWAV)
	if err != nil {
		t.Fatal(err)
	}
	if o, err := exec.Command("ffmpeg", plan.Args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, o)
	}
	if d := probeSeconds(t, filepath.Join(dir, "all.wav")); math.Abs(d-plan.Seconds) > 0.1 {
		t.Errorf("length %.2f s, want %.2f s", d, plan.Seconds)
	}
}
