package config

import "testing"

func TestFitClipIsTheSameRuleForEveryEngine(t *testing.T) {
	cases := []struct {
		name    string
		a       Animate
		seconds float64
		max     float64
		parts   int
		frames  int
		fps     int
	}{
		// Wan 5B: 4n+1 frames at 16 fps, 33 frames by default (about 2 s)
		{"wan fits", Animate{Frames: 81}, 4.3, 0, 1, 69, 16},
		{"wan in two", Animate{Frames: 33}, 4.3, 0, 3, 25, 16},
		// LTX-2.3: 8k+1 at 24 fps; a 4.3 s shot asks for 105 frames (103.2 needed, 8k+1 -> 105) in a clip of up to 121
		{"ltx fits", Animate{Engine: EngineLTX, Frames: 121}, 4.3, 0, 1, 105, 24},
		{"ltx shortest", Animate{Engine: EngineLTX, Frames: 121}, 0.2, 0, 1, 9, 24},
		// MiniMax-H3: 17k+5 at 24 fps; the default clip is 56 frames (2.3 s)
		{"minimax in two", Animate{Engine: EngineMiniMaxH3}, 4.3, 0, 2, 56, 24},
		{"minimax fits", Animate{Engine: EngineMiniMaxH3, Frames: 107}, 4.3, 0, 1, 107, 24},
		// AnimateDiff: any count at 8 fps
		{"animatediff", Animate{Engine: EngineAnimateDiff, Frames: 32}, 4.3, 0, 2, 18, 8},
		// the caller knows the clip of an engine better than the project's settings
		{"max given", Animate{Engine: EngineLTX, Frames: 49}, 4.3, 5, 1, 105, 24},
	}
	for _, c := range cases {
		got, err := c.a.FitClip(c.seconds, c.max)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got.Parts != c.parts || got.Frames != c.frames || got.FPS != c.fps {
			t.Errorf("%s: %+v, want parts %d frames %d fps %d", c.name, got, c.parts, c.frames, c.fps)
		}
		// never stretched or looped: the frames of every part cover its seconds
		if float64(got.Frames)/float64(got.FPS) < got.PartSeconds-1e-9 {
			t.Errorf("%s: %d frames at %d fps do not cover %.3f s", c.name, got.Frames, got.FPS, got.PartSeconds)
		}
		// and every count is one the engine accepts
		first, step := c.a.Resolved().frameStep()
		if got.Frames < first || (got.Frames-first)%step != 0 {
			t.Errorf("%s: %d is not a frame count of the engine", c.name, got.Frames)
		}
	}
	if _, err := (Animate{Engine: EngineLTX}).FitClip(0, 0); err == nil {
		t.Error("a clip of no length was accepted")
	}
	if got := (Animate{Engine: EngineLTX, Frames: 121}).ClipSeconds(); got < 5.03 || got > 5.05 {
		t.Errorf("the clip of LTX at 121 frames is %.3f s", got)
	}
}
