// Package effects gives a line of speech the sound of a place or a device: a voice through a radio, a telephone or a megaphone (openspec change
// import-timed-shot-prompt, D3). An effect is an ffmpeg filter graph, written here as text so that a golden test can pin it down; there are a few
// fixed presets and nothing else, no user-written graph.
package effects

import (
	"fmt"
	"strings"
)

// The presets.
const (
	// Radio is the voice of a small studio speaker: only the middle frequencies, a light compression and a bed of static at -38 dB.
	Radio = "radio"
	// Phone is a telephone line: 300 to 3000 Hz, nothing else.
	Phone = "phone"
	// Megaphone is 500 to 4000 Hz with a light distortion.
	Megaphone = "megaphone"
)

// Names are the presets, in the order they are listed to a person.
func Names() []string { return []string{Radio, Phone, Megaphone} }

// Known says whether name is a preset.
func Known(name string) bool {
	for _, n := range Names() {
		if n == name {
			return true
		}
	}
	return false
}

// noiseAmplitude is the static of the radio bed: -38 dB below full scale.
const noiseAmplitude = "0.0126"

// Graph is the filter_complex fragment that takes the audio labelled in, applies the effect and leaves the result labelled out (mono, 44.1 kHz). seconds is the
// length of the line, which the radio's static bed needs to last as long. An unknown effect is an error naming the presets.
func Graph(effect, in, out string, seconds float64) (string, error) {
	const head = "aresample=44100,aformat=sample_fmts=fltp:channel_layouts=mono"
	switch effect {
	case Radio:
		if seconds <= 0 {
			return "", fmt.Errorf("effects: the radio needs the length of the line, got %v", seconds)
		}
		return fmt.Sprintf("[%s]%s,highpass=f=300,lowpass=f=3400,acompressor=threshold=-20dB:ratio=4:attack=5:release=60:makeup=2[voice];"+
			"anoisesrc=d=%.3f:c=pink:a=%s:r=44100,aformat=sample_fmts=fltp:channel_layouts=mono[static];"+
			"[voice][static]amix=inputs=2:duration=first:normalize=0:dropout_transition=0[%s]", in, head, seconds, noiseAmplitude, out), nil
	case Phone:
		return fmt.Sprintf("[%s]%s,highpass=f=300,lowpass=f=3000[%s]", in, head, out), nil
	case Megaphone:
		return fmt.Sprintf("[%s]%s,highpass=f=500,lowpass=f=4000,volume=9dB,asoftclip=type=tanh,volume=-6dB[%s]", in, head, out), nil
	}
	return "", fmt.Errorf("effects: unknown effect %q: use %s", effect, strings.Join(Names(), ", "))
}
