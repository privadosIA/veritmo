package config

import (
	"fmt"
	"math"
)

// clipfit.go: how long a clip an animation engine makes and how many frames it must be asked for to cover a stretch of video. It is the same for every
// engine: Wan (4n+1 frames), LTX-2.3 (8k+1), MiniMax-H3 (17k+5) and AnimateDiff (any number) differ only in the grid of valid frame counts and in the frame
// rate, and the longest clip of an engine is what the project asks of it (the frames of `defaults.animate`), unless the caller says another figure.

// frameStep says which frame counts an engine accepts: first, first+step, first+2*step... (step 1 is any count from first up).
func (a Animate) frameStep() (first, step int) {
	switch {
	case a.IsLTX():
		return 9, 8
	case a.IsMiniMaxH3():
		return 5, 17
	case a.IsAnimateDiff():
		return 1, 1
	}
	return 1, 4
}

// ClipSeconds is the longest clip the engine makes with these settings: the frames of the resolved animate settings at its frame rate.
func (a Animate) ClipSeconds() float64 {
	r := a.Resolved()
	if r.FPS <= 0 {
		return 0
	}
	return float64(r.Frames) / float64(r.FPS)
}

// ClipFit is how a stretch of video is made by an engine.
type ClipFit struct {
	// Parts is how many clips the stretch is made in (1 when it fits one) and PartSeconds the length each covers.
	Parts       int
	PartSeconds float64
	// Frames is the frame count to ask the engine for each part: the smallest valid one that covers PartSeconds, never above the longest clip.
	Frames int
	// FPS is the frame rate of the clip.
	FPS int
}

// FitClip says how the engine makes `seconds` of video: in as few equal parts as the longest clip (maxSeconds, or the engine's own when it is 0) allows,
// each asked for the smallest valid frame count that covers it, so the clip is only ever trimmed, never looped or stretched. A stretch shorter than the
// shortest clip of the engine is asked for that shortest one.
func (a Animate) FitClip(seconds, maxSeconds float64) (ClipFit, error) {
	r := a.Resolved()
	if r.FPS <= 0 {
		return ClipFit{}, fmt.Errorf("the frame rate of the animation engine is not known")
	}
	if seconds <= 0 || math.IsNaN(seconds) {
		return ClipFit{}, fmt.Errorf("a clip needs a positive length, got %v", seconds)
	}
	first, step := r.frameStep()
	longest := r.Frames
	if maxSeconds > 0 {
		longest = int(math.Floor(maxSeconds*float64(r.FPS) + 1e-9))
	}
	// the largest valid count not above the longest clip
	if longest < first {
		return ClipFit{}, fmt.Errorf("the engine cannot make a clip of %.2f s: its shortest clip is %d frames at %d fps", maxSeconds, first, r.FPS)
	}
	most := first + (longest-first)/step*step
	parts := int(math.Ceil(seconds*float64(r.FPS)/float64(most) - 1e-9))
	if parts < 1 {
		parts = 1
	}
	per := seconds / float64(parts)
	need := int(math.Ceil(per*float64(r.FPS) - 1e-9))
	frames := first
	if need > first {
		frames = first + (need-first+step-1)/step*step
	}
	if frames > most {
		frames = most
	}
	return ClipFit{Parts: parts, PartSeconds: per, Frames: frames, FPS: r.FPS}, nil
}

// LTXSpeechClipFrames is the longest clip of LTX 2.3 that says a line whole on a 12 GB card: 121 frames (5.04 s at 24 fps), measured 2026-12-20 (a clip of 153
// frames does not fit; a line in a clip shorter than itself comes out without its end).
const LTXSpeechClipFrames = 121

// MeasuredClipSeconds is the longest clip an entry of a dataset may last with this engine: what was measured for LTX 2.3 (LTXSpeechClipFrames) and the frames of
// the settings for the others.
func (a Animate) MeasuredClipSeconds() float64 {
	r := a.Resolved()
	if r.FPS <= 0 {
		return 0
	}
	if a.IsLTX() {
		return float64(LTXSpeechClipFrames) / float64(r.FPS)
	}
	return a.ClipSeconds()
}
