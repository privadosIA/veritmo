package music

// lipsync.go: where the models of the lip-sync service are and the engine that runs it (the service itself is the models.Lipsync bridge of the pipeline).
// Lip sync is experimental and poor: lipsync.Warning says it wherever it is offered.

import (
	"path/filepath"

	"veritmo/internal/video/lipsync"
)

func (h *Handler) lipsyncWeightsDir() string {
	if h.lipsyncWeights != "" {
		return h.lipsyncWeights
	}
	abs, err := filepath.Abs(lipsync.WeightsDir)
	if err != nil {
		return lipsync.WeightsDir
	}
	return abs
}

func (h *Handler) lipsyncEngine() lipsync.Engine {
	return lipsync.Engine{Runner: h.heartMulaRunnerOrDefault(), Models: h.lipsyncWeightsDir(), Services: h.host.Services()}
}
