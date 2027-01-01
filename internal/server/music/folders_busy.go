package music

// folders_busy.go: what the change of a folder has to wait for and what it stops (spec folder-choice).

import (
	"context"
	"fmt"
	"sort"
)

// Busy are the folders of the songs that are being written now by a chop or by the director (they write in the projects).
func (h *Handler) Busy() []string {
	var out []string
	for _, m := range []interface{ Range(func(k, v any) bool) }{&choppingNow, &directingNow} {
		m.Range(func(k, _ any) bool {
			out = append(out, fmt.Sprint(k))
			return true
		})
	}
	sort.Strings(out)
	return out
}

// StopEngines stops the services that have models open (the music engines and the one of the voices) so that the models folder can change under them.
// It returns the ones it stopped.
func (h *Handler) StopEngines(ctx context.Context) []string {
	var stopped []string
	for _, name := range []string{engineHeartMuLa, engineDiffRhythm2, engineCLAP, engineVideoVision, engineLipsync, engineChatbox} {
		eng, ok := h.engineOf(name, false)
		if !ok {
			continue
		}
		if err := eng.Local.Stop(ctx); err == nil {
			stopped = append(stopped, name)
		}
	}
	return stopped
}
