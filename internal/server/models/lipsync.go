package models

// lipsync.go: the experimental lip-sync service (dotnet/musetalk). It appears in Environment next to the vision service, with the same start and stop. The
// pipeline's lip-sync step is available only while it runs and its model files are there, and it says in every message that the feature is experimental and poor.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/video/lipsync"
)

// Lipsync is the lip-sync service as the pipeline uses it: it checks the engine without starting it and, when it runs, calls it.
type Lipsync struct{ host Host }

func (b Lipsync) engine() *musicsvc.Engine { return b.host.LipsyncEngine() }

// Ready says whether the service can do a job now: installed, its model files there (named, with the command that makes them) and running.
func (b Lipsync) Ready(ctx context.Context) (bool, string) {
	eng := b.engine()
	if eng == nil {
		return false, "the lip-sync service is not set up in this build"
	}
	a := eng.Availability(ctx)
	b.host.OverlayLipsync(&a)
	if a.Available {
		return true, ""
	}
	if a.Reason == musicsvc.ReasonNoWeights && len(a.Missing) > 0 {
		return false, fmt.Sprintf("the model file %s is missing from %s: make the models with `%s`", strings.Join(a.Missing, ", "), lipsync.WeightsDir, lipsync.ExportCommand)
	}
	if a.Detail != "" {
		return false, a.Detail
	}
	return false, "the lip-sync service cannot be used now (" + a.Reason + ")"
}

// Lipsync re-syncs the mouth of video to audio and writes out, through the running service.
func (b Lipsync) Lipsync(ctx context.Context, video, audio, out string, cleared agegate.Cleared) (lipsync.Result, error) {
	eng := b.engine()
	if eng == nil {
		return lipsync.Result{}, errors.New("the lip-sync service is not set up in this build")
	}
	c, err := eng.Open(ctx)
	if err != nil {
		var ue *musicsvc.UnavailableError
		if errors.As(err, &ue) {
			return lipsync.Result{}, errors.New(ue.Detail)
		}
		return lipsync.Result{}, err
	}
	return lipsync.Lipsync(ctx, c, lipsync.Request{Video: video, Audio: audio, Out: out}, cleared)
}
