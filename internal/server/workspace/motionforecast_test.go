package workspace

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"veritmo/internal/project/config"
	"veritmo/internal/project/pipeline"
	"veritmo/internal/video/videoedit"
)

func TestMotionForecast_IsCorrectedByWhatTheCardTook(t *testing.T) {
	s, _ := newProjectsServer(t)
	h := s.wsHandler
	const card = "NVIDIA GeForce RTX 5060 Ti"
	big := videoedit.Card{Name: card, TotalMB: 16311}
	base := videoedit.ExpectedMotion(videoedit.EngineVace14B, []int{videoedit.FramesFor(5)}, 832, 480)
	if got, runs := h.MotionForecast(big, videoedit.EngineVace14B, 5, 480, 832); runs != 0 || got != int(math.Round(base)) {
		t.Fatalf("before any run: %d s from %d runs, want %.0f", got, runs, base)
	}

	// a run that ended: its result says what it was and its phase how long it took
	dir := t.TempDir()
	cfg := &config.Config{VideoEdit: &config.VideoEdit{Tool: videoedit.MotionControl}}
	cfg.Output.Mode = config.ModeVideoEdit
	out := filepath.Join(dir, cfg.ExportDir())
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, pipeline.VideoEditResultFile), []byte(`{"engine":"wan2.2-vace-fun-14b","duration":5.0625,"width":480,"height":832}`), 0o644); err != nil {
		t.Fatal(err)
	}
	took := int64(base * 1.5 * 1000)
	lines := []string{`{"type":"phase_end","scene_id":"` + pipeline.VideoEditScene + `","duration_ms":` + strconv.FormatInt(took, 10) + `}`}
	samples := motionSamples("run-1", card, cfg, dir, lines)
	if len(samples) != 1 || samples[0].Kind != kindMotion {
		t.Fatalf("%+v", samples)
	}
	if err := h.rm.hist.addCalibration(samples); err != nil {
		t.Fatal(err)
	}
	got, runs := h.MotionForecast(big, videoedit.EngineVace14B, 5, 480, 832)
	if runs != 1 || got < int(base*1.5)-2 || got > int(base*1.5)+2 {
		t.Errorf("after a run that took %.0f: %d s from %d runs", base*1.5, got, runs)
	}
	// another length of the same model on that card is corrected by the same factor; another card is not
	if short, _ := h.MotionForecast(big, videoedit.EngineVace14B, 2, 480, 832); float64(short) < videoedit.ExpectedMotion(videoedit.EngineVace14B, []int{videoedit.FramesFor(2)}, 480, 832)*1.4 {
		t.Errorf("2 s: %d", short)
	}
	if _, runs := h.MotionForecast(videoedit.Card{Name: "another card", TotalMB: 16311}, videoedit.EngineVace14B, 5, 480, 832); runs != 0 {
		t.Errorf("another card took %d runs", runs)
	}
	if got := motionSamples("run-2", "", cfg, dir, lines); got != nil {
		t.Errorf("a run without a card measures nothing: %+v", got)
	}
	// a 12 GB card with no run of its own starts from what such a card took
	small := videoedit.Card{Name: "a 12 GB card", TotalMB: 12282}
	if got, runs := h.MotionForecast(small, videoedit.EngineVace14B, 2, 832, 480); runs != 0 || got != int(math.Round(videoedit.ExpectedMotion(videoedit.EngineVace14B, []int{videoedit.FramesFor(2)}, 832, 480)*videoedit.TightCard14B)) {
		t.Errorf("12 GB: %d s from %d runs", got, runs)
	}
}
