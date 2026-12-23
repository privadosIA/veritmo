package workspace

// partsestimate.go estimates how long a run of the parts of a song takes (change add-song-parts, design D4c): from the timings this machine has measured for the
// same work when there are enough of them, else from a table of figures measured on a known machine and scaled by the tier of the card. Nothing is refused for
// being slow: a client shows the figure and the notices, and asks again with fewer parts.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// The tiers of a machine for this work.
const (
	DeviceGPU      = "gpu"       // a card the model fits in whole (12 GB or more)
	DeviceGPUSmall = "gpu-small" // a card where the model is loaded in pieces (under 10 GB)
	DeviceCPU      = "cpu"       // no usable card
)

// Kinds of timing sample the parts leave in the history: one for each task that makes audio from a song.
const (
	kindPartExtract  = "part-extract"
	kindPartAdd      = "part-add"
	kindPartComplete = "part-complete"
)

// smallCardMB is the memory below which the model does not fit in whole beside the decoder (the decoder asks for about 6.7 GB at a song of two minutes).
const smallCardMB = 10 * 1024

// partsTable is what a call of the engine takes, by tier (SFT model, Q8): a fixed part (loading the model and writing the file) and seconds for each second of song,
// with the machine and the date it was measured on. The 4070 figure is a line through two measures (2026-12-19, RTX 4070 12 GB, deploy/add-song-parts/timing/): 5.0 s a
// call for 30 s of song and 12.7 s for 120 s. The processor is one measure (a 30 s extract took 126 s, 14 threads) with the same fixed part. The small card is not
// measured: three times the big card's, so a client says "about".
var partsTable = map[string]struct {
	Fixed     float64
	PerSecond float64
	Measured  bool
	Machine   string
}{
	DeviceGPU:      {Fixed: 2.4, PerSecond: 0.0856, Measured: true, Machine: "RTX 4070 12 GB, 2026-12-19"},
	DeviceGPUSmall: {Fixed: 2.4 * 3, PerSecond: 0.0856 * 3, Measured: false, Machine: "scaled from the RTX 4070: the model is loaded in pieces"},
	DeviceCPU:      {Fixed: 2.4, PerSecond: 4.12, Measured: true, Machine: "14 threads of a desktop processor: a 30 s extract took 126 s, 2026-12-19"},
}

// separatePerSecond and separateFixedSeconds are what demucs takes: 114 s for a song of 135 s with 4 threads (measured on 2026-12-22).
const (
	separateFixedSeconds = 5
	separatePerSecond    = 0.8
)

// songFromScratchFactor is how many calls of a part a whole song costs (the language model, the 50 steps and the decoder); it is not measured.
const songFromScratchFactor = 3

// PartsEstimateInput says what a run is going to make.
type PartsEstimateInput struct {
	// Action is "split" (one separation by demucs for all the parts), "change" (a lego call for one part) or "add" (a lego call for each part).
	Action string
	Parts  []string
	// SongSeconds is the length of the song the parts are made from; MakesSong adds the time of making the song first.
	SongSeconds float64
	MakesSong   bool
	Model       string // the synthesis model file
}

// PartsNotice is a plain warning that goes with an estimate. It is never an error.
type PartsNotice struct {
	Code    string `json:"code"` // cpu_slow | gpu_small_slow
	Message string `json:"message"`
}

// PartsEstimate is the answer: the run's seconds, each part's, the machine tier it used, where the figure comes from and the notices.
type PartsEstimate struct {
	Seconds        int            `json:"seconds"`
	PerPartSeconds map[string]int `json:"per_part_seconds"`
	// SharedSeconds is the time of the call that serves several parts at once (the separation of a split).
	SharedSeconds int `json:"shared_seconds,omitempty"`
	// SongSeconds is the time of making the song first, when the run does.
	SongSeconds int    `json:"song_seconds,omitempty"`
	Device      string `json:"device"`
	VRAMMB      int    `json:"vram_mb"`
	// Source is where the per-call figure comes from: history (this machine's runs), table (measured elsewhere) or mixed.
	Source string `json:"source"`
	// Measured says the table's figure was measured on a machine like this tier; false means "about".
	Measured bool          `json:"measured"`
	Notices  []PartsNotice `json:"notices"`
}

// partRate is the seconds a call of the kind takes for each second of song on a card, from the history: the median of the runs that ended well in the
// latest months, with enough executions or nothing.
func (h *historyStore) partRate(gpu, kind, model string) phaseStat {
	if gpu == "" || model == "" {
		return phaseStat{}
	}
	var rows []CalibrationSample
	err := h.db.Where("server = ? AND gpu = ? AND kind = ? AND model = ? AND frames > 0 AND succeeded = ? AND at >= ?",
		h.server, gpu, kind, model, true, time.Now().UTC().Add(-historyPeriod)).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return phaseStat{}
	}
	rates := make([]float64, 0, len(rows))
	for _, r := range rows {
		rates = append(rates, r.Actual/float64(r.Frames))
	}
	sort.Float64s(rates)
	return phaseStat{Executions: len(rates), Median: percentile(rates, 0.5), P95: percentile(rates, 0.95)}
}

// EstimateParts works the time of a run of parts out for this machine.
func (h *Handler) EstimateParts(ctx context.Context, in PartsEstimateInput) PartsEstimate {
	_ = ctx
	est := PartsEstimate{PerPartSeconds: map[string]int{}, Notices: []PartsNotice{}}
	// the card the run would use: the biggest one
	var card GPUStatus
	if gpus, err := h.QueryGPUs(); err == nil {
		for _, g := range gpus {
			if g.TotalVRAMMB > card.TotalVRAMMB {
				card = g
			}
		}
	}
	est.VRAMMB = card.TotalVRAMMB
	switch {
	case card.TotalVRAMMB == 0:
		est.Device = DeviceCPU
	case card.TotalVRAMMB < smallCardMB:
		est.Device = DeviceGPUSmall
	default:
		est.Device = DeviceGPU
	}
	secs := in.SongSeconds
	if secs <= 0 {
		secs = 120
	}
	model := path.Base(in.Model)

	table := partsTable[est.Device]
	fromHistory, fromTable := 0, 0
	call := func(kind string) float64 {
		if est.Device != DeviceCPU {
			if st := h.rm.hist.partRate(card.Name, kind, model); st.Enough() {
				fromHistory++
				return st.Median * secs
			}
		}
		fromTable++
		return table.Fixed + table.PerSecond*secs
	}
	// A split is one separation by demucs, on the processor, for all the parts. A change or an add is a lego call for each part, and a take of the voice, the drums or
	// the bass is checked with demucs afterwards.
	separation := separateFixedSeconds + separatePerSecond*secs
	const mixSeconds = 3 // the render of the parts mix
	total := float64(mixSeconds)
	var perPart float64
	switch in.Action {
	case "split":
		// guitar and keyboard are a second separation, with the 6-source weights, which takes as long as the first
		if slices.ContainsFunc(in.Parts, func(p string) bool { return slices.Contains(config.ExtraStems, p) }) {
			separation *= 2
		}
		est.SharedSeconds = int(math.Round(separation))
		total += separation
		for _, p := range in.Parts {
			est.PerPartSeconds[p] = 1
			total++
		}
	default:
		add := call(kindPartAdd)
		for _, p := range in.Parts {
			cost := add
			if p == "vocals" || p == "drums" || p == "bass" {
				cost += separation
			}
			perPart = cost
			est.PerPartSeconds[p] = int(math.Round(cost))
			total += cost
		}
	}
	if in.MakesSong {
		song := (table.Fixed + table.PerSecond*secs) * songFromScratchFactor
		est.SongSeconds = int(math.Round(song))
		total += song
	}
	est.Seconds = int(math.Round(total))
	switch {
	case in.Action == "split":
		est.Source = sourceTable
	case fromHistory > 0 && fromTable > 0:
		est.Source = sourceMixed
	case fromHistory > 0:
		est.Source = sourceHistory
	default:
		est.Source = sourceTable
	}
	est.Measured = in.Action == "split" || est.Source != sourceTable || table.Measured
	if in.MakesSong && est.Source != sourceHistory {
		est.Measured = false // the time of a whole song is not measured
	}
	if in.Action == "split" { // it runs on the processor whatever the card
		return est
	}
	switch est.Device {
	case DeviceCPU:
		est.Notices = append(est.Notices, PartsNotice{Code: "cpu_slow", Message: fmt.Sprintf(
			"No graphics card can be used, so the parts are made on the processor: this will be slow, about %s for each part. You can ask for fewer parts.", plainDuration(perPart))})
	case DeviceGPUSmall:
		est.Notices = append(est.Notices, PartsNotice{Code: "gpu_small_slow", Message: fmt.Sprintf(
			"The graphics card has %.0f GB, so the model is loaded in pieces and this will be slower than on a bigger one: about %s for each part. You can ask for fewer parts.",
			float64(card.TotalVRAMMB)/1024, plainDuration(perPart))})
	}
	return est
}

// plainDuration says a number of seconds in words a person reads.
func plainDuration(s float64) string {
	switch {
	case s < 90:
		return fmt.Sprintf("%.0f seconds", math.Max(s, 1))
	case s < 90*60:
		return fmt.Sprintf("%.0f minutes", math.Round(s/60))
	}
	return fmt.Sprintf("%.1f hours", s/3600)
}

// partSamples are the timing samples of the parts a run made: one for each synthesis phase of a track that is a part, with the seconds of the song it read (in
// Frames), so the history can say how long a second of song takes this machine for each kind of call. songSeconds is the length of each song of the project.
func partSamples(runID, gpu string, names map[string]string, cfg *config.Config, lines []string, songSeconds map[string]float64, succeeded bool) []CalibrationSample {
	tracks := map[string]config.Track{}
	for _, t := range cfg.Tracks {
		tracks[t.ID] = t
	}
	var out []CalibrationSample
	for _, line := range lines {
		var ev struct {
			Type       string `json:"type"`
			SceneID    string `json:"scene_id"`
			Phase      string `json:"phase"`
			DurationMS int64  `json:"duration_ms"`
			GPU        string `json:"gpu"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil || ev.Type != "phase_end" || ev.Phase != "synth" || ev.DurationMS <= 0 {
			continue
		}
		t, ok := tracks[ev.SceneID]
		if !ok || t.PartOf == "" {
			continue
		}
		card := gpu
		if name, ok := names[ev.GPU]; ok && ev.GPU != "" {
			card = name
		}
		secs := songSeconds[t.PartOf]
		if card == "" || secs <= 0 {
			continue
		}
		kind := ""
		switch t.Task {
		case config.TaskExtract:
			kind = kindPartExtract
		case config.TaskAdd:
			kind = kindPartAdd
		case config.TaskComplete:
			kind = kindPartComplete
		default:
			continue
		}
		actual := float64(ev.DurationMS) / 1000
		model := path.Base(cfg.ForTrack(t).Defaults.Music.ResolvedSynth())
		out = append(out, CalibrationSample{RunID: runID, GPU: card, Kind: kind, Actual: actual, Model: model, Resolution: "song", Frames: int(math.Round(secs)),
			Units: 1, Succeeded: succeeded, At: time.Now().UTC()})
	}
	return out
}

// songSecondsOf is the length of each song of a project that has parts, from its manifest.
func songSecondsOf(cfg *config.Config, dir string) map[string]float64 {
	out := map[string]float64{}
	m, err := export.ReadMusicManifest(filepath.Join(dir, cfg.ExportDir(), "manifest.json"))
	if err != nil {
		return out
	}
	for _, e := range m.Tracks {
		if e.AudioSeconds > out[e.TrackID] {
			out[e.TrackID] = e.AudioSeconds
		}
	}
	return out
}
