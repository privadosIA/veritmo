package models

import (
	"testing"

	"veritmo/internal/server/modelcat"
)

func TestCatalogTiming_ImageModelsAndVideoBundlesCarryIt(t *testing.T) {
	for _, e := range catalog {
		if e.Kind != "model" && e.Kind != "video" {
			if e.Timing != nil {
				t.Errorf("%s (%s) should not carry a timing", e.ID, e.Kind)
			}
			continue
		}
		if isLoRAAddOn(e) {
			continue // a LoRA that goes with a bundle runs nothing by itself: no timing
		}
		if e.Timing == nil || e.Timing.Seconds <= 0 || e.Timing.Resolution == "" || e.Timing.Steps <= 0 {
			t.Errorf("%s has no usable timing: %+v", e.ID, e.Timing)
			continue
		}
		if e.Kind == "video" && e.Timing.Frames <= 0 {
			t.Errorf("%s is a clip: its timing needs the frames", e.ID)
		}
	}
	h3 := catalogEntryByID(t, "video-minimax-h3-ref2va-q4")
	if h3.Timing.Seconds != 258 || h3.Timing.TurboSeconds != 96 || h3.Timing.TurboSteps != 4 || !h3.Timing.Measured {
		t.Errorf("MiniMax H3 timing = %+v", h3.Timing)
	}
}

// isLoRAAddOn says whether a catalog entry is only LoRA files: an add-on for a bundle, not a model that runs by itself.
func isLoRAAddOn(e modelcat.Entry) bool {
	for _, f := range e.Files {
		if f.Role != "lora" {
			return false
		}
	}
	return len(e.Files) > 0
}
