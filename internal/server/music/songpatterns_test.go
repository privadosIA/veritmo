package music

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"veritmo/internal/music/audiomeasure"
	"veritmo/internal/music/kit"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

func patternsPath(suffix string) string { return "/api/projects/faro/songs/song/patterns" + suffix }

// lofiKit makes a kit with a kick, a snare and a hat in the store of the server.
func lofiKit(t *testing.T, s *testServer, name string) {
	t.Helper()
	if _, err := s.kitStore().Create(name); err != nil {
		t.Fatal(err)
	}
	for _, snd := range []struct {
		name string
		kind kit.Kind
		x    []float32
	}{{"kick", kit.Kick, synthKick(0.9, 0.4)}, {"snare", kit.Snare, synthSnare(0.8, 0.4)}, {"hat", kit.Hat, synthSnare(0.5, 0.1)}} {
		p, err := kit.Upload(snd.x, snd.name, snd.kind)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.kitStore().AddSound(name, p, false); err != nil {
			t.Fatal(err)
		}
	}
}

func cellsOn(n int, on ...int) []map[string]any {
	out := make([]map[string]any, n)
	for i := range out {
		out[i] = map[string]any{"on": false}
	}
	for _, i := range on {
		out[i] = map[string]any{"on": true}
	}
	return out
}

func groove() map[string]any {
	return map[string]any{"kit": "lofi", "steps": 16, "step": "1/16", "from_bar": 1, "to_bar": 3, "rows": []map[string]any{
		{"sound": "kick", "cells": cellsOn(16, 0, 8)},
		{"sound": "snare", "cells": cellsOn(16, 4, 12), "volume": 0.8, "pan": -0.2},
	}}
}

func TestPatterns_SaveReadReplaceAndDelete(t *testing.T) {
	s := partsServer(t, partsSongYAML)
	lofiKit(t, s, "lofi")
	h := s.Handler()
	if rec := doJSON(t, h, http.MethodGet, patternsPath(""), nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"patterns":[]`) {
		t.Fatalf("no patterns: %d %s", rec.Code, rec.Body)
	}
	rec := doJSON(t, h, http.MethodPut, patternsPath("/groove"), groove())
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var got config.Pattern
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Name != "groove" || got.Kit != "lofi" || len(got.Rows) != 2 {
		t.Errorf("%+v", got)
	}
	// it is in the definition of the song, with the checks of a definition
	cfg, err := s.Workspace.ProjectConfig("faro")
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := cfg.PatternOf("song", "groove"); !ok || p.Rows[1].VolumeOf() != 0.8 || !p.Rows[0].Cells[8].On {
		t.Fatalf("the definition: %+v", p)
	}
	if rec := doJSON(t, h, http.MethodGet, patternsPath("/groove"), nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"groove"`) {
		t.Errorf("get: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, h, http.MethodGet, patternsPath(""), nil); !strings.Contains(rec.Body.String(), `"groove"`) {
		t.Errorf("list: %s", rec.Body)
	}
	body := groove()
	body["to_bar"] = 5
	if rec := doJSON(t, h, http.MethodPut, patternsPath("/groove"), body); rec.Code != http.StatusOK {
		t.Errorf("replace: %d %s", rec.Code, rec.Body)
	}
	cfg, _ = s.Workspace.ProjectConfig("faro")
	if len(cfg.Tracks[0].Patterns) != 1 || cfg.Tracks[0].Patterns[0].ToBar != 5 {
		t.Errorf("replace left %+v", cfg.Tracks[0].Patterns)
	}
	if rec := doJSON(t, h, http.MethodDelete, patternsPath("?name=groove"), nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, h, http.MethodGet, patternsPath("/groove"), nil); rec.Code != 404 {
		t.Errorf("after delete: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodDelete, patternsPath("?name=groove"), nil); rec.Code != 404 {
		t.Errorf("delete twice: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodDelete, patternsPath(""), nil); rec.Code != 400 {
		t.Errorf("delete with no name: %d", rec.Code)
	}
}

func TestPatterns_Refusals(t *testing.T) {
	s := partsServer(t, partsSongYAML)
	lofiKit(t, s, "lofi")
	h := s.Handler()
	put := func(path string, body map[string]any) *httptest.ResponseRecorder {
		return doJSON(t, h, http.MethodPut, path, body)
	}
	cases := []struct {
		name string
		path string
		edit func(map[string]any)
		want int
		says string
	}{
		{"no kit", "/groove", func(b map[string]any) { b["kit"] = "ghost" }, 422, "no kit"},
		{"a sound the kit lacks", "/groove", func(b map[string]any) {
			b["rows"] = []map[string]any{{"sound": "cowbell", "cells": cellsOn(16, 0)}}
		}, 422, "no sound cowbell"},
		{"steps", "/groove", func(b map[string]any) { b["steps"] = 4 }, 422, "steps"},
		{"cells", "/groove", func(b map[string]any) { b["steps"] = 8 }, 422, "cells"},
		{"bars", "/groove", func(b map[string]any) { b["to_bar"] = 1 }, 422, "to_bar"},
		{"name of the path", "/groove", func(b map[string]any) { b["name"] = "other" }, 400, "not the one of the path"},
		{"a name that cannot be", "/Not-Valid", func(b map[string]any) {}, 422, "name"},
	}
	for _, c := range cases {
		b := groove()
		c.edit(b)
		rec := put(patternsPath(c.path), b)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), c.says) {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body)
		}
	}
	if rec := doJSON(t, h, http.MethodPut, "/api/projects/faro/songs/ghost/patterns/groove", groove()); rec.Code != 404 {
		t.Errorf("a song that is not there: %d", rec.Code)
	}
	cfg, _ := s.Workspace.ProjectConfig("faro")
	if len(cfg.Tracks[0].Patterns) != 0 {
		t.Errorf("a refusal wrote %+v", cfg.Tracks[0].Patterns)
	}
}

func TestPatterns_APartIsNotASong(t *testing.T) {
	s := seededParts(t)
	lofiKit(t, s, "lofi")
	rec := doJSON(t, s.Handler(), http.MethodPut, "/api/projects/faro/songs/song-drums/patterns/groove", groove())
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "part of") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// pulseTrack is a mono signal at the sample rate of the analysis with a click every beat: a steady 120 BPM pulse for seconds seconds.
func pulseTrack(seconds, bpm float64) []float32 {
	out := make([]float32, int(seconds*audiomeasure.Rate))
	period := 60 / bpm
	for t := 0.0; t < seconds-0.05; t += period {
		start := int(t * audiomeasure.Rate)
		for i := 0; i < 300 && start+i < len(out); i++ {
			out[start+i] = float32(0.9 * math.Exp(-float64(i)/60) * math.Sin(float64(i)*0.6))
		}
	}
	return out
}

// songAudioFake makes ffmpeg decode the song as `song` and its drums part as `drums` (a file whose path says "drums"): the two files of the test project are tones.
func songAudioFake(s *testServer, song, drums []float32) *runner.FakeRunner {
	fr := runner.NewFakeRunner()
	sb, db := kitSamples(song), kitSamples(drums)
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name != "ffmpeg" {
			return runner.ScriptedResult{}
		}
		for _, a := range inv.Args {
			if strings.Contains(a, "drums") {
				return runner.ScriptedResult{Stdout: db}
			}
		}
		return runner.ScriptedResult{Stdout: sb}
	})
	s.MediaRunner = fr
	return fr
}

// drumLoop is `bars` bars of 120 BPM drums at the kit rate, the first bar starting at `start` s: a kick on beat 1 and a snare on beat 3.
func drumLoop(bars int, start float64) []float32 {
	x := make([]float32, int((start+float64(bars)*2+1)*kit.Rate))
	for b := 0; b < bars; b++ {
		mixAt(x, start+float64(b)*2, synthKick(0.9, 0.4))
		mixAt(x, start+float64(b)*2+1, synthSnare(0.7, 0.4))
	}
	return x
}

func patternGridOf(t *testing.T, h http.Handler, name string) PatternGrid {
	t.Helper()
	rec := doJSON(t, h, http.MethodGet, "/api/projects/faro/songs/song/patterns/"+name+"/grid", nil)
	if rec.Code != 200 {
		t.Fatalf("grid: %d %s", rec.Code, rec.Body)
	}
	var g PatternGrid
	_ = json.Unmarshal(rec.Body.Bytes(), &g)
	return g
}

func TestPatterns_GridFromTheDrumsPutsBarOneOnTheKick(t *testing.T) {
	s := seededParts(t)
	lofiKit(t, s, "lofi")
	h := s.Handler()
	body := groove()
	body["from_bar"], body["to_bar"] = 2, 4
	if rec := doJSON(t, h, http.MethodPut, "/api/projects/faro/songs/song/patterns/groove", body); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// the song is a 120 BPM pulse, the drums come in 0.3 s late with a kick every bar: bar 1 is the first kick at or after the start
	fr := songAudioFake(s, pulseTrack(24, 120), drumLoop(12, 0.3))
	g := patternGridOf(t, h, "groove")
	if g.Pattern != "groove" || g.Source != "drums" || math.Abs(g.BPM-120) > 0.3 {
		t.Fatalf("%+v", g)
	}
	// bars 2 and 3 start 2 s apart, at the kicks (0.3 + 2 and 0.3 + 4), and the 32 steps of the two bars are 0.125 s apart
	if len(g.Bars) != 2 || g.Bars[0].Bar != 2 || math.Abs(g.Bars[0].At-2.3) > 0.02 || math.Abs(g.Bars[1].At-4.3) > 0.02 {
		t.Errorf("bars %+v", g.Bars)
	}
	if len(g.Steps) != 32 || g.Steps[16].Bar != 3 || g.Steps[16].Step != 1 || math.Abs(g.Steps[1].At-g.Steps[0].At-0.125) > 0.01 {
		t.Errorf("steps %+v ... %+v", g.Steps[:2], g.Steps[16])
	}
	// the same song again is answered from the cache: ffmpeg is not run a second time
	before := len(fr.Calls())
	patternGridOf(t, h, "groove")
	if len(fr.Calls()) != before {
		t.Errorf("the grid was computed again: %d calls", len(fr.Calls())-before)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/projects/faro/songs/song/patterns/ghost/grid", nil); rec.Code != 404 {
		t.Errorf("a pattern that is not there: %d", rec.Code)
	}
	// the manual adjustments move the steps: two steps later and 10 ms earlier, with the tempo as it is
	body["offset_steps"], body["offset_ms"] = 2, -10
	if rec := doJSON(t, h, http.MethodPut, "/api/projects/faro/songs/song/patterns/groove", body); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	moved := patternGridOf(t, h, "groove")
	if math.Abs(moved.Steps[0].At-(g.Steps[0].At+0.25-0.01)) > 0.003 || math.Abs(moved.Bars[0].At-g.Bars[0].At) > 0.001 {
		t.Errorf("the offset: first step %v, was %v (bars do not move)", moved.Steps[0].At, g.Steps[0].At)
	}
	// a tempo ratio of 2 packs the 16 steps into half a bar
	body["offset_steps"], body["offset_ms"], body["tempo_ratio"] = 0, 0, 2
	doJSON(t, h, http.MethodPut, "/api/projects/faro/songs/song/patterns/groove", body)
	if fast := patternGridOf(t, h, "groove"); len(fast.Steps) != 64 || math.Abs(fast.Steps[1].At-fast.Steps[0].At-0.0625) > 0.005 {
		t.Errorf("ratio 2: %d steps, %v apart", len(fast.Steps), fast.Steps[1].At-fast.Steps[0].At)
	}
}

func TestPatterns_GridWithoutDrumsIsRegular(t *testing.T) {
	s := seededParts(t)
	lofiKit(t, s, "lofi")
	h := s.Handler()
	body := groove()
	body["from_bar"], body["to_bar"] = 2, 4
	doJSON(t, h, http.MethodPut, "/api/projects/faro/songs/song/patterns/groove", body)
	// the drums part has no attack in it: the regular grid of the tracked beats is used
	songAudioFake(s, pulseTrack(24, 120), make([]float32, 10*kit.Rate))
	g := patternGridOf(t, h, "groove")
	if g.Source != "bpm" || math.Abs(g.BPM-120) > 4 {
		t.Fatalf("%+v", g)
	}
	if len(g.Bars) != 2 || g.Bars[0].Bar != 2 || math.Abs(g.Bars[1].At-g.Bars[0].At-2) > 0.1 {
		t.Errorf("bars %+v", g.Bars)
	}
	if len(g.Steps) != 32 || math.Abs(g.Steps[1].At-g.Steps[0].At-0.125) > 0.01 {
		t.Errorf("steps %+v", g.Steps[:2])
	}
}

func TestPatterns_GridRefusals(t *testing.T) {
	// a song that was not made has no audio to lay a pattern on
	s := partsServer(t, partsSongYAML)
	lofiKit(t, s, "lofi")
	if rec := doJSON(t, s.Handler(), http.MethodPut, patternsPath("/groove"), groove()); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodGet, patternsPath("/groove/grid"), nil); rec.Code != 422 || !strings.Contains(rec.Body.String(), "has not been made") {
		t.Errorf("no audio: %d %s", rec.Code, rec.Body)
	}
	// a song of silence has no beats and no tempo
	s2 := seededParts(t)
	lofiKit(t, s2, "lofi")
	doJSON(t, s2.Handler(), http.MethodPut, "/api/projects/faro/songs/song/patterns/groove", groove())
	songAudioFake(s2, make([]float32, 10*audiomeasure.Rate), make([]float32, 10*kit.Rate))
	if rec := doJSON(t, s2.Handler(), http.MethodGet, "/api/projects/faro/songs/song/patterns/groove/grid", nil); rec.Code != 422 || !strings.Contains(rec.Body.String(), "no beats and no tempo") {
		t.Errorf("silence: %d %s", rec.Code, rec.Body)
	}
}
