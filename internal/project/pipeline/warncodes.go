package pipeline

// The codes of the warnings a screen says in its own language; their figures go in the values of the event.
const (
	warnLowMemory          = "low_memory"
	warnGPUPlan            = "gpu_plan"
	warnLipsyncSkipped     = "lipsync_skipped"
	warnLipsyncNoFace      = "lipsync_frames_without_face"
	warnCoverSkipped       = "cover_skipped"
	warnLoudnessNotEvened  = "loudness_not_evened"
	warnFixedTempo         = "fixed_tempo"
	warnClipWithoutSound   = "clip_without_sound"
	warnOverlayOutsideClip = "overlay_outside_scene"
)

// detail is the values of a warning whose only figure is what the tool that failed said.
func detail(err error) map[string]any { return map[string]any{"detail": err.Error()} }
