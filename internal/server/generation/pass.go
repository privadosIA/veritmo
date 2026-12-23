package generation

import (
	"math"

	"veritmo/internal/project/config"
)

// The longest clip each engine makes in one pass, from what has been measured (change play-clips-forward, D1). Only LTX 2.3 has been measured beyond the
// clip its option makes by itself; for the others that clip is the longest pass there is a figure for.

// The measures of LTX 2.3, both at 768x416: 121 frames on the 12 GB RTX 4070 (config.LTXSpeechClipFrames) and 185 on the 16 GB RTX 5060 Ti
// (2026-10-20: 177 and 185 start, 193 or more fail while the weights are prepared).
const (
	ltxPassFramesLargeCard = 185
	ltxLargeCardMB         = 16000
	ltxPassPixels          = 768 * 416
	// ltxPassPixelMargin is how much larger than the measured picture still counts as it: 137 frames also fit the 12 GB card, 13% above 121, and the
	// other shapes of the same level differ from 16:9 by a few per cent.
	ltxPassPixelMargin = 1.1
)

// passCard is the memory the longest pass is worked out with: that of the smallest card that can load the model, because a run is not tied to a card.
func (m planMachine) passCard(modelMB int) int {
	card := 0
	for _, mb := range m.Cards {
		if mb >= modelMB && (card == 0 || mb < card) {
			card = mb
		}
	}
	if card == 0 {
		return m.VRAMMB
	}
	return card
}

// longestPass is the most frames the option makes in one pass on this machine at the resolution res; own is the clip it makes by itself, which is the
// least the answer can be.
func longestPass(engine string, modelMB int, m planMachine, res string, own int) int {
	if engine != config.EngineLTX {
		return own
	}
	frames := config.LTXSpeechClipFrames
	if m.passCard(modelMB) >= ltxLargeCardMB {
		frames = ltxPassFramesLargeCard
	}
	// A larger picture than the measured one has room for fewer frames.
	if px := float64(resPixels(res)); px > ltxPassPixels*ltxPassPixelMargin {
		frames = int(math.Floor(float64(frames) * ltxPassPixels / px))
		frames = 1 + (frames-1)/8*8 // the engine's grid: 8k+1
	}
	return max(frames, own)
}
