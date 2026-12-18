package config

import (
	"math"
	"strings"
	"testing"
)

func lineF(v float64) *float64 { return &v }

func TestLayoutLines(t *testing.T) {
	// the case of the spec: Luna 2.1 s and Teo 1.4 s last 2.1 + 0.4 + 1.4 + 0.6
	starts, total := LayoutLines([]SceneLine{{Text: "a"}, {Text: "b"}}, []float64{2.1, 1.4})
	if math.Abs(starts[0]) > 1e-9 || math.Abs(starts[1]-2.5) > 1e-9 || math.Abs(total-4.5) > 1e-9 {
		t.Errorf("starts %v, total %v", starts, total)
	}
	// a line with its own start waits for it, but never starts before the one before has ended
	starts, total = LayoutLines([]SceneLine{{Text: "a"}, {Text: "b", Start: lineF(5)}, {Text: "c", Start: lineF(1)}}, []float64{2, 1, 1})
	if starts[1] != 5 || math.Abs(starts[2]-6.4) > 1e-9 || math.Abs(total-8) > 1e-9 {
		t.Errorf("starts %v, total %v", starts, total)
	}
}

func TestValidateSceneLines(t *testing.T) {
	c := &Config{Defaults: Defaults{Voice: "voices/a.onnx"}}
	stat := func(p string) string { return p }
	scene := Scene{ID: "s1", Lines: []SceneLine{{Text: "hola"}}}
	// the voice file does not exist only when a line brings its own (the default voice is checked with the defaults)
	if errs := c.validateSceneLines(scene, stat); len(errs) != 0 {
		t.Errorf("a scene with lines is valid: %v", errs)
	}
	for name, tc := range map[string]struct {
		scene Scene
		want  string
	}{
		"narration too": {Scene{ID: "s1", TTSText: "x", Lines: []SceneLine{{Text: "hola"}}}, "mutually exclusive"},
		"silent too":    {Scene{ID: "s1", SilenceSeconds: lineF(2), Lines: []SceneLine{{Text: "hola"}}}, "silence_seconds"},
		"empty text":    {Scene{ID: "s1", Lines: []SceneLine{{Text: " "}}}, "has no text"},
		"long":          {Scene{ID: "s1", Lines: []SceneLine{{Text: strings.Repeat("a", 221)}}}, "at most 220"},
		"order":         {Scene{ID: "s1", Lines: []SceneLine{{Text: "a", Start: lineF(3)}, {Text: "b", Start: lineF(1)}}}, "in order"},
		"own voice":     {Scene{ID: "s1", Lines: []SceneLine{{Text: "a", Voice: "voices/none.onnx"}}}, "does not exist"},
	} {
		errs := c.validateSceneLines(tc.scene, stat)
		if len(errs) == 0 || !strings.Contains(errs[0].Error(), tc.want) {
			t.Errorf("%s: %v", name, errs)
		}
	}
	noVoice := &Config{}
	if errs := noVoice.validateSceneLines(scene, stat); len(errs) == 0 || !strings.Contains(errs[0].Error(), "no voice") {
		t.Errorf("a line with no voice: %v", errs)
	}
}
