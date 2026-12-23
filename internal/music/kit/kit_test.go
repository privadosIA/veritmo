package kit

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
)

// The sounds below are synthetic: a kick is a falling sine, a snare is noise and a tone, a hat is bright noise. Nothing here is a recording.

func noise(n int, seed int64) []float64 {
	r := rand.New(rand.NewSource(seed))
	out := make([]float64, n)
	for i := range out {
		out[i] = r.Float64()*2 - 1
	}
	return out
}

func kick(amp float64, seconds float64) []float32 {
	n := int(seconds * Rate)
	out := make([]float32, n)
	var phase float64
	for i := range out {
		t := float64(i) / Rate
		f := 50 + 110*math.Exp(-t*30)
		phase += 2 * math.Pi * f / Rate
		out[i] = float32(amp * math.Exp(-t*9) * math.Sin(phase))
	}
	return out
}

func snare(amp float64, seconds float64) []float32 {
	n := int(seconds * Rate)
	out := make([]float32, n)
	ns := noise(n, 7)
	for i := range out {
		t := float64(i) / Rate
		out[i] = float32(amp * math.Exp(-t*18) * (0.7*ns[i] + 0.5*math.Sin(2*math.Pi*190*t)))
	}
	return out
}

func hat(amp float64, seconds float64) []float32 {
	n := int(seconds * Rate)
	out := make([]float32, n)
	ns := noise(n, 11)
	prev := 0.0
	for i := range out {
		t := float64(i) / Rate
		hp := ns[i] - prev // a first difference: bright
		prev = ns[i]
		out[i] = float32(amp * math.Exp(-t*70) * hp * 0.5)
	}
	return out
}

func place(dst []float32, at float64, src []float32) {
	start := int(at * Rate)
	for i, v := range src {
		if start+i < len(dst) {
			dst[start+i] += v
		}
	}
}

func rmsDB(x []float32) float64 {
	var s float64
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return dbOf(math.Sqrt(s / float64(len(x))))
}

func TestCheckName(t *testing.T) {
	for _, ok := range []string{"a", "lofi-kit", "kick2", "0"} {
		if err := CheckName(ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "-a", "A", "a b", "a/b", "..", strings.Repeat("a", 41)} {
		if err := CheckName(bad); !errors.Is(err, ErrName) {
			t.Errorf("%q accepted: %v", bad, err)
		}
	}
}

func TestParseKind(t *testing.T) {
	if k, err := ParseKind(""); err != nil || k != Other {
		t.Errorf("empty = %v %v", k, err)
	}
	if k, err := ParseKind("hat"); err != nil || k != Hat {
		t.Errorf("hat = %v %v", k, err)
	}
	if _, err := ParseKind("cowbell"); err == nil || !strings.Contains(err.Error(), "kind") {
		t.Errorf("a kind that does not exist: %v", err)
	}
}

func TestCutLimitsByKind(t *testing.T) {
	// a kick and a hat with a long tail: the kick stops at 0.6 s and the hat at 0.3 s however long they ring
	k := Cut(append(make([]float32, 3000), kick(0.9, 2)...), Kick)
	if k == nil || float64(len(k))/Rate > 0.6+0.001 {
		t.Fatalf("kick of %d samples", len(k))
	}
	long := hat(0.6, 1.5)
	for i := range long { // a tail that does not fall: what a 909 hat of a model does
		long[i] += float32(0.02 * math.Sin(float64(i)/3))
	}
	h := Cut(long, Hat)
	if h == nil || float64(len(h))/Rate > 0.3+0.001 {
		t.Fatalf("hat of %d samples", len(h))
	}
	s := Cut(snare(0.9, 3), Snare)
	if s == nil || float64(len(s))/Rate > 0.8+0.001 {
		t.Fatalf("snare of %d samples", len(s))
	}
}

func TestCutTrimsTheSilenceBeforeAndFadesAfter(t *testing.T) {
	x := append(make([]float32, Rate/2), snare(0.8, 0.4)...) // half a second of silence first
	h := Cut(x, Snare)
	if h == nil {
		t.Fatal("no hit")
	}
	if float64(len(h))/Rate > 0.45 {
		t.Errorf("the silence before was not trimmed: %.2f s", float64(len(h))/Rate)
	}
	if math.Abs(float64(h[len(h)-1])) > 1e-4 {
		t.Errorf("the end is not faded: %v", h[len(h)-1])
	}
	if PeakDB(h) > -1+0.01 {
		t.Errorf("peak %.2f dB over the ceiling", PeakDB(h))
	}
}

func TestCutOfNothing(t *testing.T) {
	if Cut(nil, Kick) != nil || Cut(make([]float32, 5000), Kick) != nil {
		t.Error("silence is not a hit")
	}
	if Cut(make([]float32, 100), Kick) != nil {
		t.Error("a click of 2 ms is not a hit")
	}
}

func TestEvenBringsQuietAndLoudToTheSameLevel(t *testing.T) {
	quiet, loud := Cut(snare(0.05, 0.5), Snare), Cut(snare(0.9, 0.5), Snare)
	if d := math.Abs(rmsDB(quiet) - rmsDB(loud)); d > 1.5 {
		t.Errorf("levels differ by %.1f dB", d)
	}
	if PeakDB(quiet) > -0.99 || PeakDB(loud) > -0.99 {
		t.Errorf("peaks %.2f and %.2f over -1 dBFS", PeakDB(quiet), PeakDB(loud))
	}
}

func TestHitsCountsOnlyDistinctHits(t *testing.T) {
	one := kick(0.9, 0.5)
	if n := Hits(one); n != 1 {
		t.Errorf("one kick = %d hits", n)
	}
	two := make([]float32, Rate)
	place(two, 0, kick(0.9, 0.3))
	place(two, 0.4, kick(0.9, 0.3))
	if n := Hits(two); n != 2 {
		t.Errorf("two kicks 0.4 s apart = %d hits", n)
	}
	if n := Hits(make([]float32, 1000)); n != 0 {
		t.Errorf("silence = %d hits", n)
	}
	// a tail that comes back 30 dB under is not a second hit
	tail := make([]float32, Rate)
	place(tail, 0, kick(0.9, 0.3))
	place(tail, 0.5, kick(0.02, 0.2))
	if n := Hits(tail); n != 1 {
		t.Errorf("a ghost 33 dB under the hit = %d hits", n)
	}
}

func TestClassOfTheThreeKinds(t *testing.T) {
	cases := []struct {
		name string
		x    []float32
		want Kind
	}{{"kick", kick(0.9, 0.3), Kick}, {"snare", snare(0.9, 0.3), Snare}, {"hat", hat(0.9, 0.2), Hat}}
	for _, c := range cases {
		got, _, ok := Class(c.x)
		if !ok || got != c.want {
			t.Errorf("%s classed %v (ok=%v)", c.name, got, ok)
		}
	}
	if _, _, ok := Class(make([]float32, 100)); ok {
		t.Error("a click is no kind")
	}
	sine := make([]float32, 4000)
	for i := range sine {
		sine[i] = float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/Rate))
	}
	if _, _, ok := Class(sine); ok {
		t.Error("a pure 1 kHz tone is none of the three")
	}
}

// loop is four bars of drums: a loud kick on 1 and 3, a snare on 2 and 4, and a hat on every eighth that is 20 dB under them.
func loop() []float32 {
	x := make([]float32, 8*Rate)
	for beat := 0; beat < 16; beat++ {
		at := float64(beat) * 0.5
		if beat%2 == 0 {
			place(x, at, kick(0.9, 0.4))
		} else {
			place(x, at, snare(0.7, 0.4))
		}
	}
	for e := 0; e < 32; e++ {
		place(x, float64(e)*0.25+0.125, hat(0.09, 0.1))
	}
	return x
}

func TestOnsetsPerBandKeepsTheQuietHats(t *testing.T) {
	x := loop()
	// with only a few onsets per band the hats of the high band are still there: they are not crowded out by the kicks and the snares
	ons := OnsetsPerBand(x, 12)
	if len(ons) < 12 {
		t.Fatalf("%d onsets", len(ons))
	}
	offBeat := 0
	for _, o := range ons {
		if f := math.Mod(o, 0.25); f > 0.1 && f < 0.15 { // the hats sit at 0.125 past a sixteenth
			offBeat++
		}
	}
	if offBeat == 0 {
		t.Errorf("no hat among %d onsets: %v", len(ons), ons)
	}
}

func TestSongKitFindsKickSnareAndHat(t *testing.T) {
	got := SongKit(loop(), "demo/song")
	kinds := map[Kind]Prepared{}
	for _, p := range got {
		kinds[p.Sound.Kind] = p
	}
	for _, k := range []Kind{Kick, Snare, Hat} {
		p, ok := kinds[k]
		if !ok {
			t.Fatalf("no %s found among %d sounds", k, len(got))
		}
		if p.Sound.Origin != OriginSong || p.Sound.Song != "demo/song" || p.Sound.Name != string(k) {
			t.Errorf("%s: %+v", k, p.Sound)
		}
		if float64(len(p.Samples))/Rate > LimitOf(k).MaxSeconds+0.001 {
			t.Errorf("%s of %d samples is over its limit", k, len(p.Samples))
		}
		if Hits(p.Samples) != 1 {
			t.Errorf("%s is %d hits", k, Hits(p.Samples))
		}
	}
	if len(SongKit(make([]float32, 3*Rate), "x")) != 0 {
		t.Error("silence gave a kit")
	}
}

func TestCleanestKeepsTheLeastBleed(t *testing.T) {
	best := Cleanest([]Candidate{{Kind: Kick, Bleed: 0.3, At: 1}, {Kind: Kick, Bleed: 0.05, At: 2}, {Kind: Hat, Bleed: 0.2, At: 3}})
	if best[Kick].At != 2 || best[Hat].At != 3 || len(best) != 2 {
		t.Errorf("%+v", best)
	}
}

func TestGeneratedKeepsOnlySingleHits(t *testing.T) {
	if _, ok := Generated(kick(0.9, 1), "k1", Kick, "m", "p"); !ok {
		t.Error("a single kick was refused")
	}
	two := make([]float32, 2*Rate)
	place(two, 0, snare(0.9, 0.3))
	place(two, 0.6, snare(0.9, 0.3))
	if _, ok := Generated(two, "s1", Snare, "m", "p"); ok {
		t.Error("two snares were kept")
	}
	if _, ok := Generated(kick(0.9, 1), "Bad Name", Kick, "m", "p"); ok {
		t.Error("a bad name was kept")
	}
	p, _ := Generated(kick(0.9, 1), "k1", Kick, "stable-audio", "a kick")
	if p.Sound.Origin != OriginGenerated || p.Sound.Model != "stable-audio" || p.Sound.Prompt != "a kick" {
		t.Errorf("%+v", p.Sound)
	}
}

func TestPromptWording(t *testing.T) {
	if got := Prompt("a dry 808 kick"); got != "a dry 808 kick, one shot, single hit, tight, studio" {
		t.Errorf("%q", got)
	}
	if got := Prompt("Tight kick, One Shot, Single Hit, Tight, Studio"); got != "Tight kick, One Shot, Single Hit, Tight, Studio" {
		t.Errorf("the wording was added twice: %q", got)
	}
	if got := Prompt(""); got != Wording {
		t.Errorf("%q", got)
	}
}

func f32le(x []float32) []byte {
	out := make([]byte, len(x)*4)
	for i, v := range x {
		binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(v))
	}
	return out
}

func TestDecode(t *testing.T) {
	run := runner.NewFakeRunner()
	run.Script(runner.ScriptedResult{Stdout: f32le(kick(0.9, 0.5))})
	x, err := Decode(context.Background(), run, "in.mp3", MaxUploadSecond)
	if err != nil || len(x) != Rate/2 {
		t.Fatalf("%d samples, %v", len(x), err)
	}
	c := run.Calls()[0]
	if c.Name != "ffmpeg" || !strings.Contains(strings.Join(c.Args, " "), "-t 6") || !strings.Contains(strings.Join(c.Args, " "), "-ar 44100") {
		t.Errorf("%v", c.Args)
	}
	run.Script(runner.ScriptedResult{Stdout: f32le(make([]float32, 6*Rate))})
	if _, err := Decode(context.Background(), run, "long.mp3", MaxUploadSecond); err == nil || !strings.Contains(err.Error(), "longer than 5 s") {
		t.Errorf("a file of 6 s: %v", err)
	}
	run.Script(runner.ScriptedResult{Stdout: nil})
	if _, err := Decode(context.Background(), run, "empty.mp3", MaxUploadSecond); err == nil {
		t.Error("an empty decode was accepted")
	}
	run.Script(runner.ScriptedResult{Err: errors.New("exit status 1")})
	if _, err := Decode(context.Background(), run, "bad.mp3", MaxUploadSecond); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("a file that is not audio: %v", err)
	}
}

func TestUpload(t *testing.T) {
	p, err := Upload(append(make([]float32, 4000), snare(0.5, 0.5)...), "mine", Snare)
	if err != nil {
		t.Fatal(err)
	}
	if p.Sound.Origin != OriginUploaded || p.Sound.Kind != Snare || p.Sound.Seconds <= 0 || p.Sound.Seconds > 0.8 {
		t.Errorf("%+v", p.Sound)
	}
	if _, err := Upload(make([]float32, Rate), "mine", Snare); !errors.Is(err, ErrNoHit) {
		t.Errorf("silence: %v", err)
	}
	if _, err := Upload(snare(0.5, 0.5), "No Good", Snare); !errors.Is(err, ErrName) {
		t.Errorf("a bad name: %v", err)
	}
}

func TestWAVRoundTrip(t *testing.T) {
	x := Cut(snare(0.8, 0.4), Snare)
	back, err := DecodeWAV(EncodeWAV(x))
	if err != nil || len(back) != len(x) {
		t.Fatalf("%d of %d samples, %v", len(back), len(x), err)
	}
	for i := range x {
		if math.Abs(float64(x[i]-back[i])) > 1.0/32000 {
			t.Fatalf("sample %d: %v vs %v", i, x[i], back[i])
		}
	}
	if _, err := DecodeWAV([]byte("nope")); err == nil {
		t.Error("garbage was read")
	}
}

func TestStore(t *testing.T) {
	s := &Store{Dir: filepath.Join(t.TempDir(), "kits")}
	if l, err := s.List(); err != nil || len(l) != 0 {
		t.Fatalf("an empty store: %v %v", l, err)
	}
	if _, err := s.Create("lofi"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create("lofi"); !errors.Is(err, ErrExists) {
		t.Errorf("a second kit of the name: %v", err)
	}
	if _, err := s.Create("../x"); !errors.Is(err, ErrName) {
		t.Errorf("a path as a name: %v", err)
	}
	p, _ := Upload(snare(0.5, 0.5), "snare", Snare)
	if _, err := s.AddSound("lofi", p, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSound("lofi", p, false); !errors.Is(err, ErrExists) {
		t.Errorf("a second sound of the name: %v", err)
	}
	if _, err := s.AddSound("lofi", p, true); err != nil {
		t.Errorf("replace: %v", err)
	}
	if _, err := s.AddSound("nope", p, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("a kit that is not there: %v", err)
	}
	k, err := s.Get("lofi")
	if err != nil || len(k.Sounds) != 1 || k.Sounds[0].Kind != Snare {
		t.Fatalf("%+v %v", k, err)
	}
	path, err := s.AudioPath("lofi", "snare")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if back, err := DecodeWAV(data); err != nil || len(back) != len(p.Samples) {
		t.Errorf("the file kept: %d samples, %v", len(back), err)
	}
	if _, err := s.AudioPath("lofi", "ghost"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a sound that is not there: %v", err)
	}
	// another store on the same folder sees it (it is on disk)
	if l, _ := (&Store{Dir: s.Dir}).List(); len(l) != 1 || l[0].Name != "lofi" {
		t.Errorf("%+v", l)
	}
	if err := s.DeleteSound("lofi", "snare"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the file stays: %v", err)
	}
	if err := s.DeleteSound("lofi", "snare"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice: %v", err)
	}
	if err := s.Delete("lofi"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("lofi"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting a kit twice: %v", err)
	}
}

func TestStoreFull(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	_, _ = s.Create("big")
	p, _ := Upload(snare(0.5, 0.5), "a", Snare)
	for i := 0; i < MaxSounds; i++ {
		p.Sound.Name = "s" + string(rune('a'+i/26)) + string(rune('a'+i%26))
		if _, err := s.AddSound("big", p, false); err != nil {
			t.Fatalf("sound %d: %v", i, err)
		}
	}
	p.Sound.Name = "one-more"
	if _, err := s.AddSound("big", p, false); !errors.Is(err, ErrFull) {
		t.Errorf("%v", err)
	}
}

func TestSorted(t *testing.T) {
	k := Kit{Sounds: []Sound{{Name: "b", Kind: Hat}, {Name: "z", Kind: Kick}, {Name: "a", Kind: Kick}}}
	got := k.Sorted()
	if got[0].Name != "a" || got[1].Name != "z" || got[2].Name != "b" {
		t.Errorf("%+v", got)
	}
}
