package pipeline

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

func TestOffscreenKey(t *testing.T) {
	cfg := &config.Config{}
	if OffscreenKey(cfg, config.Scene{}) != "" {
		t.Error("a scene without off-screen lines has no key: its clip keeps the hash it had")
	}
	a := config.Scene{OffscreenLines: []config.OffscreenLine{{Text: "Orgullo.", Voice: "chatbox:casting", At: 0, Effect: "radio"}}}
	b := a
	b.OffscreenLines = []config.OffscreenLine{{Text: "Orgullo.", Voice: "chatbox:casting", At: 0.5, Effect: "radio"}}
	c := a
	c.OffscreenLines = []config.OffscreenLine{{Text: "Orgullo.", Voice: "chatbox:casting", At: 0}}
	if OffscreenKey(cfg, a) == "" || OffscreenKey(cfg, a) == OffscreenKey(cfg, b) || OffscreenKey(cfg, a) == OffscreenKey(cfg, c) {
		t.Error("the key follows the time and the effect of the lines")
	}
	// and it reaches the clip's hash, only when there are lines
	p := cache.ClipParams{MotionType: "static"}
	plain := cache.ClipHash(p)
	p.Offscreen = OffscreenKey(cfg, a)
	if cache.ClipHash(p) == plain {
		t.Error("the clip hash does not follow the off-screen lines")
	}
}

func TestOffscreenArgs(t *testing.T) {
	args := offscreenMixArgs("cache/amb.wav", []string{"tmp/a.wav", "tmp/b.wav"}, []float64{0, 3.25}, "cache/out.wav")
	got := strings.Join(args, " ")
	for _, want := range []string{"-i cache/amb.wav -i tmp/a.wav -i tmp/b.wav", "[1:a]aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo,adelay=0|0[m1]",
		"adelay=3250|3250[m2]", "[m0][m1][m2]amix=inputs=3:duration=longest:normalize=0:dropout_transition=0[out]", "-map [out]"} {
		if !strings.Contains(got, want) {
			t.Errorf("the mix lacks %q:\n%s", want, got)
		}
	}
	fx, err := offscreenEffectArgs("radio", "in.wav", "out.wav", 1.5)
	if err != nil || !strings.Contains(strings.Join(fx, " "), "highpass=f=300,lowpass=f=3400") {
		t.Errorf("effect args: %v %v", fx, err)
	}
	if _, err := offscreenEffectArgs("echo", "in.wav", "out.wav", 1); err == nil {
		t.Error("an unknown effect was accepted")
	}
}

// toneSynth is a speaking program that says every line as a tone of a fixed length: a real WAV on stdout, as Piper writes it.
type toneSynth struct {
	seconds float64
	said    []string
}

func (s *toneSynth) Run(_ context.Context, _ string, args []string, stdin io.Reader, stdout io.Writer) (string, error) {
	text, _ := io.ReadAll(stdin)
	s.said = append(s.said, string(text)+"|"+args[indexOf(args, "--model")+1])
	const rate = 22050
	n := int(s.seconds * rate)
	var pcm bytes.Buffer
	for i := 0; i < n; i++ {
		_ = binary.Write(&pcm, binary.LittleEndian, int16(8000*math.Sin(2*math.Pi*440*float64(i)/rate)))
	}
	var h bytes.Buffer
	h.WriteString("RIFF")
	_ = binary.Write(&h, binary.LittleEndian, uint32(36+pcm.Len()))
	h.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		_ = binary.Write(&h, binary.LittleEndian, v)
	}
	h.WriteString("data")
	_ = binary.Write(&h, binary.LittleEndian, uint32(pcm.Len()))
	_, _ = stdout.Write(append(h.Bytes(), pcm.Bytes()...))
	return "", nil
}

func realAudioTools(t *testing.T) {
	t.Helper()
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip("no " + b)
		}
	}
}

// With real ffmpeg: the lines are spoken once each by their voice, given the effect, laid at their times over the model's audio, and a line that would end after
// the scene is refused naming the scene and the line.
func TestMixOffscreen_RealFFmpeg(t *testing.T) {
	realAudioTools(t)
	chdirTemp(t)
	ex := runner.NewExecRunner()
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=f=220:d=5", "-ar", "44100", "-ac", "2", "-y", "cache/amb.wav").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	scene := config.Scene{ID: "s1", OffscreenLines: []config.OffscreenLine{
		{Text: "Orgullo.", Voice: "chatbox:casting", At: 0, Effect: "radio"},
		{Text: "Culpa.", Voice: "chatbox:casting", At: 3},
	}}
	synth := &toneSynth{seconds: 1}
	store := newArtifactStore(".")
	em := events.New(io.Discard, true)
	out, err := mixOffscreen(context.Background(), scene, "cache/amb.wav", 5, synth, ex, assembleRunnerAdapter{r: ex}, store, em, "", "tmp", false)
	if err != nil {
		t.Fatal(err)
	}
	if out != "cache/scene_s1.offscreen.wav" {
		t.Errorf("the mix is at %q", out)
	}
	if len(synth.said) != 2 || !strings.HasSuffix(synth.said[0], "|chatbox:casting") {
		t.Errorf("the voices spoke %v", synth.said)
	}
	d, err := probe.Duration(context.Background(), ex, out)
	if err != nil || math.Abs(d.Seconds()-5) > 0.15 {
		t.Errorf("the mix lasts %v (%v): as long as the model's audio", d, err)
	}
	// the same lines again come from the store: nobody speaks
	synth2 := &toneSynth{seconds: 1}
	if _, err := mixOffscreen(context.Background(), scene, "cache/amb.wav", 5, synth2, ex, assembleRunnerAdapter{r: ex}, store, em, "", "tmp", false); err != nil || len(synth2.said) != 0 {
		t.Errorf("a line already spoken is not spoken again: %v %v", err, synth2.said)
	}
	// a line that ends after the scene
	scene.OffscreenLines[1].At = 4.5
	if _, err := mixOffscreen(context.Background(), scene, "cache/amb.wav", 5, &toneSynth{seconds: 1}, ex, assembleRunnerAdapter{r: ex}, store, em, "", "tmp", false); err == nil ||
		!strings.Contains(err.Error(), `scene "s1": offscreen_lines[1]`) || !strings.Contains(err.Error(), "ends after the scene") {
		t.Errorf("want a refusal naming the scene and the line, got %v", err)
	}
	if _, err := os.Stat(filepath.Join("cache", "scene_s1.offscreen.wav")); err != nil {
		t.Error(err)
	}
}
