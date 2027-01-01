package library3d

import (
	"context"

	"veritmo/internal/assets3d/generate"
)

// StopEngines stops the 3D engines so that the models folder can change under them. It returns the ones it stopped.
func (h *Handler) StopEngines(ctx context.Context) []string {
	if h.svc == nil {
		return nil
	}
	var stopped []string
	for _, name := range generate.Engines() {
		if err := h.svc.Stop(ctx, name); err == nil {
			stopped = append(stopped, name)
		}
	}
	return stopped
}
