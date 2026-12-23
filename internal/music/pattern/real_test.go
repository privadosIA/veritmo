package pattern

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/music/audiomeasure"
	"veritmo/internal/music/beatgrid"
	"veritmo/internal/music/kit"
	"veritmo/internal/platform/runner"
)

// TestRealSongs is a measurement, not a check: it is skipped unless VERITMO_PATTERN_SONGS lists `song:drums` pairs (audio files, separated by ;). For each song it
// reports the grid of the beat tracker of the song map (as the first version of the patterns used it), the regular grid, and the grid fitted to the drums, against
// the kicks and snares of the drums part. The drums grid is judged on attacks it was not fitted to: it is fitted to every other attack and measured on the ones left out.
func TestRealSongs(t *testing.T) {
	list := os.Getenv("VERITMO_PATTERN_SONGS")
	if list == "" {
		t.Skip("set VERITMO_PATTERN_SONGS=song.wav:drums.wav;... to measure")
	}
	ctx := context.Background()
	for _, pair := range strings.Split(list, ";") {
		ps := strings.Split(pair, ":")
		full, err := kit.Decode(ctx, runner.NewExecRunner(), ps[0], 0)
		if err != nil {
			t.Fatal(err)
		}
		lo := make([]float32, len(full)/2) // the 22.05 kHz the server reads songs at
		for i := range lo {
			lo[i] = (full[2*i] + full[2*i+1]) / 2
		}
		seconds := float64(len(lo)) / audiomeasure.Rate
		dr, err := kit.Decode(ctx, runner.NewExecRunner(), ps[1], 0)
		if err != nil {
			t.Fatal(err)
		}
		hits := DrumHitsOf(kit.FromDrums(dr, 64))
		sort.Slice(hits, func(i, j int) bool { return hits[i].At < hits[j].At })

		// median distance of attacks to the nearest 1/16 step of a grid (a rigid grid at tempo bpm is 27 ms by chance)
		dist := func(g Grid, list []DrumHit) (median float64, within int) {
			var ds []float64
			for _, h := range list {
				// beat position of the attack, then the distance to the nearest sixteenth of a beat in seconds
				var x float64
				if g.Source() == SourceBPM && len(g.Beats) < 2 {
					x = (h.At - g.Phase) * g.BPM / 60
				} else {
					i := sort.SearchFloat64s(g.Beats, h.At) - 1
					if i < 0 || i+1 >= len(g.Beats) {
						continue
					}
					x = float64(i) + (h.At-g.Beats[i])/(g.Beats[i+1]-g.Beats[i])
				}
				d := math.Abs(x*4-math.Round(x*4)) / 4 // beats
				ds = append(ds, d*60/g.BPM)
			}
			sort.Float64s(ds)
			for _, d := range ds {
				if d < 0.03 {
					within++
				}
			}
			return ds[len(ds)/2], 100 * within / len(ds)
		}
		name := filepath.Base(ps[0])
		bpm := 0.0
		if m := audiomeasure.Measure(lo); m.BPM != nil {
			bpm = *m.BPM
		}
		hint := 0.0
		if tr, ok := beatgrid.Track(lo, audiomeasure.Rate, bpm); ok {
			hint = tr.BPM
			raw := Grid{Beats: tr.Beats, BPM: tr.BPM}
			reg, _ := Regular(tr.Beats, seconds)
			mr, wr := dist(raw, hits)
			mg, wg := dist(reg, hits)
			t.Logf("%s: %d kick/snare attacks. tracker beats %.1f BPM: median %.0f ms from a 1/16 step (%d%% within 30 ms); regular grid %.1f BPM: median %.0f ms (%d%%)", name, len(hits), tr.BPM, mr*1000, wr, reg.BPM, mg*1000, wg)
		}
		if len(hits) < 2*DrumMinHits {
			t.Logf("%s: too few attacks", name)
			continue
		}
		var half, rest []DrumHit // fitted to every other attack, measured on the ones left out
		for i, h := range hits {
			if i%2 == 0 {
				half = append(half, h)
			} else {
				rest = append(rest, h)
			}
		}
		g, fit, ok := FitDrums(hits, seconds, hint)
		if !ok {
			t.Logf("%s: the drums are too loose to fit (the regular grid of the tracked beats is used)", name)
			continue
		}
		gh, fh, okh := FitDrums(half, seconds, hint)
		line := ""
		if okh {
			m2, w2 := dist(gh, rest)
			line = " | fitted to every other attack (tempo " + ftoa(fh.BPM) + "), the ones left out are " + ftoa(m2*1000) + " ms from a step (" + ftoa(float64(w2)) + "% within 30 ms)"
		}
		m, w := dist(g, hits)
		t.Logf("%s: drums grid %.2f BPM (strength %.2f, random %.2f), bar 1 at %.3f s on beat %d of the drums' phase; attacks median %.0f ms from a step (%d%% within 30 ms)%s", name, fit.BPM, fit.Strength, 1/math.Sqrt(float64(len(hits))), g.BarTime(1), fit.DownbeatBeat, m*1000, w, line)
	}
}

func ftoa(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64) }
