package workspace

import (
	"context"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

// withCards gives the test server the cards nvidia-smi would list: each line is "index, name, free MB, total MB"; no line is a machine with no card.
func withCards(t *testing.T, s *testServer, cards ...string) {
	t.Helper()
	if len(cards) == 0 {
		s.look = func(name string) (string, error) { return "", context.DeadlineExceeded }
		return
	}
	s.look = func(name string) (string, error) { return "/fake/" + name, nil }
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		return runner.ScriptedResult{Stdout: []byte(strings.Join(cards, "\n") + "\n")}
	})
	s.envRunner = fr
}

func partsInput(action string, parts ...string) PartsEstimateInput {
	return PartsEstimateInput{Action: action, Parts: parts, SongSeconds: 120, Model: "acestep-v15-sft-Q8_0.gguf"}
}

func TestEstimateParts_TiersAndNotices(t *testing.T) {
	s := newTestServer(t)
	five := partsInput("split", "drums", "bass", "vocals", "guitar", "keyboard")

	withCards(t, s, "0, NVIDIA GeForce RTX 4070, 11000, 12282")
	big := s.EstimateParts(context.Background(), five)
	if big.Device != DeviceGPU || big.Source != sourceTable || !big.Measured || len(big.Notices) != 0 || big.VRAMMB != 12282 {
		t.Fatalf("a card that fits: %+v", big)
	}
	if big.PerPartSeconds["drums"] != 13 || big.Seconds != 66 {
		t.Errorf("seconds: %+v", big)
	}

	withCards(t, s, "0, NVIDIA GeForce RTX 3070, 7000, 8192")
	small := s.EstimateParts(context.Background(), five)
	if small.Device != DeviceGPUSmall || len(small.Notices) != 1 || small.Notices[0].Code != "gpu_small_slow" || small.Seconds <= big.Seconds || small.Measured {
		t.Fatalf("a card of 8 GB: %+v", small)
	}

	withCards(t, s)
	cpu := s.EstimateParts(context.Background(), five)
	if cpu.Device != DeviceCPU || len(cpu.Notices) != 1 || cpu.Notices[0].Code != "cpu_slow" || cpu.Seconds <= small.Seconds || !strings.Contains(cpu.Notices[0].Message, "slow") {
		t.Fatalf("no card: %+v", cpu)
	}

	// fewer parts: less time, the same figure for each part
	two := s.EstimateParts(context.Background(), partsInput("split", "drums", "bass"))
	if two.Seconds >= cpu.Seconds || two.PerPartSeconds["drums"] != cpu.PerPartSeconds["drums"] {
		t.Errorf("two parts: %+v against %+v", two, cpu)
	}
}

func TestEstimateParts_ActionsAndTheSongItself(t *testing.T) {
	s := newTestServer(t)
	withCards(t, s, "0, NVIDIA GeForce RTX 4070, 11000, 12282")
	split := s.EstimateParts(context.Background(), partsInput("split", "drums"))
	change := s.EstimateParts(context.Background(), partsInput("change", "drums"))
	if change.PerPartSeconds["drums"] < 2*split.PerPartSeconds["drums"]-1 || change.PerPartSeconds["drums"] > 2*split.PerPartSeconds["drums"] {
		t.Errorf("a change is an add and an extract: %+v %+v", change, split)
	}
	many := s.EstimateParts(context.Background(), partsInput("add", "strings", "brass"))
	if many.SharedSeconds == 0 || many.PerPartSeconds["strings"] != split.PerPartSeconds["drums"] {
		t.Errorf("several parts are a complete and an extract each: %+v", many)
	}
	in := partsInput("split", "drums")
	in.MakesSong = true
	with := s.EstimateParts(context.Background(), in)
	if with.SongSeconds == 0 || with.Seconds <= split.Seconds || with.Measured {
		t.Errorf("the song when the run makes it: %+v", with)
	}
}

// Once the machine has timed the same calls enough times, its own figure replaces the table.
func TestEstimateParts_TheHistoryTakesOver(t *testing.T) {
	s := newTestServer(t)
	withCards(t, s, "0, NVIDIA GeForce RTX 4070, 11000, 12282")
	h := s.wsHandler
	seed := func(n int) {
		for i := 0; i < n; i++ {
			if err := h.SeedRow(&CalibrationSample{RunID: "r", Server: h.rm.hist.server, GPU: "NVIDIA GeForce RTX 4070", Kind: kindPartExtract, Actual: 6, Model: "acestep-v15-sft-Q8_0.gguf",
				Resolution: "song", Frames: 120, Units: 1, Succeeded: true, At: time.Now().UTC()}); err != nil {
				t.Fatal(err)
			}
		}
	}
	seed(2)
	if e := s.EstimateParts(context.Background(), partsInput("split", "drums")); e.Source != sourceTable {
		t.Fatalf("two runs are not enough: %+v", e)
	}
	seed(1)
	e := s.EstimateParts(context.Background(), partsInput("split", "drums"))
	if e.Source != sourceHistory || e.PerPartSeconds["drums"] != 6 || !e.Measured {
		t.Fatalf("three runs: %+v", e)
	}
	if mixed := s.EstimateParts(context.Background(), partsInput("change", "drums")); mixed.Source != sourceMixed {
		t.Errorf("an add that was never timed makes it mixed: %+v", mixed)
	}
}

// A run of parts leaves a sample for each call it made, per second of song, and only for the tracks that are parts.
func TestPartSamples(t *testing.T) {
	plan, err := config.EnsureSongParts([]byte(songPartsDef), "song", []string{"drums"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadBytes(plan.Definition)
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{
		`{"type":"phase_end","scene_id":"song-drums","phase":"synth","duration_ms":12700}`,
		`{"type":"phase_end","scene_id":"song","phase":"synth","duration_ms":40000}`,
		`{"type":"phase_end","scene_id":"song-drums","phase":"export","duration_ms":100}`,
	}
	got := partSamples("run-1", "NVIDIA GeForce RTX 4070", nil, cfg, lines, map[string]float64{"song": 120}, true)
	if len(got) != 1 || got[0].Kind != kindPartExtract || got[0].Frames != 120 || got[0].Actual != 12.7 || got[0].Model != "acestep-v15-sft-Q8_0.gguf" || !got[0].Succeeded {
		t.Fatalf("samples: %+v", got)
	}
	if none := partSamples("run-1", "NVIDIA GeForce RTX 4070", nil, cfg, lines, map[string]float64{}, true); len(none) != 0 {
		t.Errorf("a song of unknown length gives no sample: %+v", none)
	}
}
