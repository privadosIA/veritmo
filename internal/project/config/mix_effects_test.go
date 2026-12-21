package config

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestClipEffects_ValidOnesAreAccepted(t *testing.T) {
	c := mixCfg(Mix{ID: "final", Clips: []Clip{{
		Track: "base", Highpass: fp(80), Lowpass: fp(12000),
		EQ:         &ClipEQ{Low: fp(-24), Mid: fp(24), High: fp(3), MidFreq: fp(8000)},
		Compressor: &ClipCompressor{Threshold: fp(-60), Ratio: fp(20), Attack: fp(0.1), Release: fp(2000), Makeup: fp(24)},
		Reverb:     &ClipReverb{Amount: fp(1), Size: fp(0)},
		Pan:        fp(-1),
	}, {Track: "voz", Variant: ip(1), Pan: fp(1), Reverb: &ClipReverb{}}}})
	if err := c.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

// Every refusal names the mix, the clip and the field.
func TestClipEffects_OutOfRangeIsRefusedNamingMixClipAndField(t *testing.T) {
	for name, tc := range map[string]struct {
		clip Clip
		want string
	}{
		"pan above":        {Clip{Track: "base", Pan: fp(2)}, `mix "final" clip 2: pan must be between -1 and 1, got 2`},
		"pan below":        {Clip{Track: "base", Pan: fp(-1.01)}, "pan must be between -1 and 1"},
		"highpass":         {Clip{Track: "base", Highpass: fp(10)}, "highpass must be between 20 and 20000 Hz, got 10"},
		"lowpass":          {Clip{Track: "base", Lowpass: fp(30000)}, "lowpass must be between 20 and 20000 Hz"},
		"crossed cut-offs": {Clip{Track: "base", Highpass: fp(5000), Lowpass: fp(500)}, "highpass (5000 Hz) must be below lowpass (500 Hz)"},
		"eq gain":          {Clip{Track: "base", EQ: &ClipEQ{High: fp(25)}}, "eq.high must be between -24 and 24 dB, got 25"},
		"eq low":           {Clip{Track: "base", EQ: &ClipEQ{Low: fp(-30)}}, "eq.low must be between"},
		"eq mid freq":      {Clip{Track: "base", EQ: &ClipEQ{MidFreq: fp(50)}}, "eq.mid_freq must be between 100 and 8000 Hz"},
		"comp threshold":   {Clip{Track: "base", Compressor: &ClipCompressor{Threshold: fp(5)}}, "compressor.threshold must be between -60 and 0 dB"},
		"comp ratio":       {Clip{Track: "base", Compressor: &ClipCompressor{Ratio: fp(0.5)}}, "compressor.ratio must be between 1 and 20"},
		"comp attack":      {Clip{Track: "base", Compressor: &ClipCompressor{Attack: fp(500)}}, "compressor.attack must be between 0.1 and 200 ms"},
		"comp release":     {Clip{Track: "base", Compressor: &ClipCompressor{Release: fp(1)}}, "compressor.release must be between 10 and 2000 ms"},
		"comp makeup":      {Clip{Track: "base", Compressor: &ClipCompressor{Makeup: fp(30)}}, "compressor.makeup must be between 0 and 24 dB"},
		"reverb amount":    {Clip{Track: "base", Reverb: &ClipReverb{Amount: fp(1.5)}}, "reverb.amount must be between 0 and 1"},
		"reverb size":      {Clip{Track: "base", Reverb: &ClipReverb{Size: fp(-0.1)}}, "reverb.size must be between 0 and 1"},
	} {
		t.Run(name, func(t *testing.T) {
			err := mixCfg(Mix{ID: "final", Clips: []Clip{{Track: "base"}, tc.clip}}).Validate()
			wantErr(t, err, tc.want)
			wantErr(t, err, `mix "final" clip 2`)
		})
	}
}

func TestClipEffects_NoneMeansNil(t *testing.T) {
	cl := Clip{Track: "base", Gain: fp(0.8)}
	if cl.HasEffects() || cl.ResolvedEffects() != nil {
		t.Fatal("a clip with no effect has no effects")
	}
	// an empty setting is still an effect asked for, with its defaults
	e := Clip{Compressor: &ClipCompressor{}, Reverb: &ClipReverb{}, EQ: &ClipEQ{}}.ResolvedEffects()
	if e == nil || *e.Compressor.Threshold != -18 || *e.Compressor.Ratio != 3 || *e.Compressor.Attack != 20 || *e.Compressor.Release != 250 || *e.Compressor.Makeup != 0 ||
		*e.Reverb.Amount != 0.3 || *e.Reverb.Size != 0.5 || *e.EQ.MidFreq != 1000 || *e.EQ.Low != 0 {
		t.Fatalf("defaults = %+v", e)
	}
	raw, _ := json.Marshal(Clip{Track: "base"}.ResolvedEffects())
	if string(raw) != "null" {
		t.Errorf("json = %s", raw)
	}
}

// The YAML a person writes reaches the clip.
func TestClipEffects_ReadFromYAML(t *testing.T) {
	cfg, err := LoadBytes([]byte(`project: p
output:
  mode: music
defaults:
  music:
    models_dir: m
tracks:
  - id: base
    prompt: folk
mixes:
  - id: final
    clips:
      - track: base
        highpass: 90
        eq: {high: 3, mid: -2, mid_freq: 2500}
        compressor: {threshold: -18, ratio: 3}
        reverb: {amount: 0.2, size: 0.7}
        pan: -0.4
`))
	if err != nil {
		t.Fatal(err)
	}
	cl := cfg.Mixes[0].Clips[0]
	if *cl.Highpass != 90 || *cl.EQ.High != 3 || *cl.EQ.MidFreq != 2500 || *cl.Compressor.Ratio != 3 || *cl.Reverb.Size != 0.7 || *cl.Pan != -0.4 {
		t.Fatalf("clip = %+v", cl)
	}
	if cl.Compressor.Attack != nil {
		t.Error("what the YAML did not say stays unset until it is resolved")
	}
	// a misspelt effect, or a setting an effect does not have, is an error and not silence
	for _, bad := range []string{"reverbb: {amount: 1}", "reverb: {amout: 1}", "eq: {treble: 3}"} {
		_, err := LoadBytes([]byte("project: p\nmixes:\n  - id: m\n    clips:\n      - file: a.mp3\n        " + bad + "\n"))
		if err == nil || !strings.Contains(err.Error(), "not found in type") {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
}
