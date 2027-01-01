package workspace

// motionforecast.go: how long a clip of motion control will take on a card: the figure measured on the reference card for its model, length and size,
// times what this card showed in its own runs of the tool.

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"veritmo/internal/project/config"
	"veritmo/internal/project/pipeline"
	"veritmo/internal/video/videoedit"
)

// motionSamples is the sample of a run of motion control that ended well: what its one phase took against the figure of the reference card.
func motionSamples(runID, gpu string, cfg *config.Config, dir string, lines []string) []CalibrationSample {
	if gpu == "" || cfg.VideoEdit == nil || cfg.VideoEdit.Tool != videoedit.MotionControl {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, cfg.ExportDir(), pipeline.VideoEditResultFile))
	var res videoedit.Result
	if err != nil || json.Unmarshal(raw, &res) != nil || res.Engine == "" {
		return nil
	}
	pieces := res.Pieces
	if len(pieces) == 0 {
		pieces = []int{videoedit.FramesFor(int(res.Duration))}
	}
	expected := videoedit.ExpectedMotion(res.Engine, pieces, res.Width, res.Height)
	for _, line := range lines {
		var ev struct {
			Type       string `json:"type"`
			SceneID    string `json:"scene_id"`
			DurationMS int64  `json:"duration_ms"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil || ev.Type != "phase_end" || ev.SceneID != pipeline.VideoEditScene || ev.DurationMS <= 0 {
			continue
		}
		actual := float64(ev.DurationMS) / 1000
		ratio := actual / expected
		if ratio < calibrationMinRatio || ratio > calibrationMaxRatio {
			return nil
		}
		return []CalibrationSample{{RunID: runID, GPU: gpu, Kind: kindMotion, Expected: expected, Actual: actual, Ratio: ratio, At: time.Now().UTC(),
			Model: res.Engine, Resolution: cfg.Defaults.Resolution, Frames: videoedit.FramesFor(int(res.Duration)), Units: 1, Succeeded: true}}
	}
	return nil
}

// MotionForecast is how many seconds a clip of motion control should take on a card, and from how many runs of the tool on it that is known (0: from
// the speed of the card in general or from the reference card alone; for a card that only makes the shortest clip with the 14B, from what was measured
// on one).
func (h *Handler) MotionForecast(c videoedit.Card, engine string, seconds, w, height int) (expected, runs int) {
	card := c.Name
	base := videoedit.ExpectedMotion(engine, videoedit.MotionPieces(c.TotalMB, seconds), w, height)
	var ratios []float64
	if err := h.rm.hist.db.Model(&CalibrationSample{}).Where("gpu = ? AND server = ? AND kind = ? AND model = ?", card, h.rm.hist.server, kindMotion, engine).
		Order("id DESC").Limit(calibrationWindow).Pluck("ratio", &ratios).Error; err != nil || len(ratios) == 0 {
		if _, most := videoedit.MotionModelFor(c.TotalMB); engine == videoedit.EngineVace14B && most == videoedit.MinMotionSeconds {
			// its speed in general says little: what takes long is moving the model in and out of it
			return int(math.Round(base * videoedit.TightCard14B)), 0
		}
		if f, _, ok := h.rm.hist.speedOf(card); ok {
			return int(math.Round(base * f)), 0
		}
		return int(math.Round(base)), 0
	}
	sort.Float64s(ratios)
	m := ratios[len(ratios)/2]
	if len(ratios)%2 == 0 {
		m = (ratios[len(ratios)/2-1] + ratios[len(ratios)/2]) / 2
	}
	return int(math.Round(base * m)), len(ratios)
}

// BusyCards are the cards a run holds or waits for, by index; "" is a run that named none.
func (h *Handler) BusyCards() map[string]bool { return h.rm.busyLanes() }
