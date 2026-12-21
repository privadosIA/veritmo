package effects

import (
	"os/exec"
	"strings"
	"testing"
)

// The graphs are pinned down: changing a number changes the sound of every line that uses the effect.
func TestGraphGoldens(t *testing.T) {
	for name, tc := range map[string]struct {
		effect  string
		seconds float64
		want    string
	}{
		"radio": {Radio, 2.5, "[in]aresample=44100,aformat=sample_fmts=fltp:channel_layouts=mono,highpass=f=300,lowpass=f=3400,acompressor=threshold=-20dB:ratio=4:attack=5:release=60:makeup=2[voice];" +
			"anoisesrc=d=2.500:c=pink:a=0.0126:r=44100,aformat=sample_fmts=fltp:channel_layouts=mono[static];" +
			"[voice][static]amix=inputs=2:duration=first:normalize=0:dropout_transition=0[out]"},
		"phone":     {Phone, 0, "[in]aresample=44100,aformat=sample_fmts=fltp:channel_layouts=mono,highpass=f=300,lowpass=f=3000[out]"},
		"megaphone": {Megaphone, 0, "[in]aresample=44100,aformat=sample_fmts=fltp:channel_layouts=mono,highpass=f=500,lowpass=f=4000,volume=9dB,asoftclip=type=tanh,volume=-6dB[out]"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Graph(tc.effect, "in", "out", tc.seconds)
			if err != nil || got != tc.want {
				t.Errorf("got %q (%v)\nwant %q", got, err, tc.want)
			}
		})
	}
}

func TestGraphErrors(t *testing.T) {
	if _, err := Graph("echo", "in", "out", 1); err == nil || !strings.Contains(err.Error(), "radio, phone, megaphone") {
		t.Errorf("an unknown effect names the presets: %v", err)
	}
	if _, err := Graph(Radio, "in", "out", 0); err == nil {
		t.Error("the radio without a length was accepted")
	}
	if !Known(Radio) || Known("Radio") || Known("") {
		t.Error("Known")
	}
}

// With ffmpeg at hand, each graph runs on one second of a tone: a golden string that ffmpeg does not accept is no good.
func TestGraphsRunInFFmpeg(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	for _, e := range Names() {
		g, _ := Graph(e, "in", "out", 1)
		cmd := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "sine=f=440:d=1", "-filter_complex", strings.Replace(g, "[in]", "[0:a]", 1), "-map", "[out]", "-f", "null", "-")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: ffmpeg refused the graph: %v\n%s", e, err, out)
		}
	}
}
