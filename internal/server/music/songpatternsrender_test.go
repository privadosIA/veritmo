package music

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"veritmo/internal/music/audiomeasure"
	"veritmo/internal/music/kit"
	"veritmo/internal/platform/runner"
)

// pulsed makes the song of the test sound like 8 s of a 120 BPM pulse to the analysis (the audio the server reads is the one the fake runner returns).
func pulsed(s *testServer) {
	songAudioFake(s, pulseTrack(8, 120), make([]float32, 4*kit.Rate))
}

func putGroove(t *testing.T, s *testServer) {
	t.Helper()
	body := groove()
	body["to_bar"] = 3 // 4 s at 120 BPM
	if rec := doJSON(t, s.Handler(), http.MethodPut, patternsPath("/groove"), body); rec.Code != http.StatusCreated {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
}

type partsAnswer struct {
	Parts []struct {
		Part    string  `json:"part"`
		State   string  `json:"state"`
		Audio   string  `json:"audio"`
		Pattern string  `json:"pattern"`
		Volume  float64 `json:"volume"`
		Mute    bool    `json:"mute"`
		Licence *struct {
			Commercial string `json:"commercial"`
			Name       string `json:"name"`
		} `json:"licence"`
	} `json:"parts"`
}

func partsOf(t *testing.T, s *testServer) partsAnswer {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/faro/songs/song/parts", nil)
	if rec.Code != 200 {
		t.Fatalf("parts: %d %s", rec.Code, rec.Body)
	}
	var v partsAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	return v
}

func TestPatternRender_APartOfTheSongInTheMix(t *testing.T) {
	s := seededParts(t)
	lofiKit(t, s, "lofi")
	pulsed(s)
	putGroove(t, s)
	h := s.Handler()
	rec := doJSON(t, h, http.MethodPost, patternsPath("/groove/render"), nil)
	if rec.Code != 200 {
		t.Fatalf("render: %d %s", rec.Code, rec.Body)
	}
	var ans PatternRender
	_ = json.Unmarshal(rec.Body.Bytes(), &ans)
	// 4 bars-worth: bars 1 and 2, kick on 1 and 9 and snare on 5 and 13 of each = 8 hits; the song lasts 8 s
	if ans.Part != "pattern-groove" || ans.Cached || ans.Hits != 8 || ans.Seconds != 8 || ans.Licence.Commercial != "yes" || len(ans.Sounds) != 2 || !strings.HasSuffix(ans.Audio, "/sources/song-pattern-groove.wav") {
		t.Fatalf("%+v", ans)
	}
	file := filepath.Join(s.Workspace.SourcesDir("faro"), "song-pattern-groove.wav")
	wav, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(wav[0:4]) != "RIFF" || binary.LittleEndian.Uint16(wav[22:]) != 2 || len(wav) != 44+8*44100*4 {
		t.Errorf("the file: channels %d, %d bytes", binary.LittleEndian.Uint16(wav[22:]), len(wav))
	}
	// the song's mixer has it as a part, with the others, and the mix of the parts was made with it
	v := partsOf(t, s)
	var got bool
	for _, p := range v.Parts {
		if p.Part == "pattern-groove" {
			got = true
			if p.State != "ready" || p.Pattern != "groove" || p.Volume != 1 || p.Mute || p.Audio != ans.Audio || p.Licence == nil || p.Licence.Commercial != "yes" {
				t.Errorf("part: %+v", p)
			}
		}
	}
	if !got || len(v.Parts) != 5 { // the four of the split and the pattern
		t.Errorf("the parts: %+v", v.Parts)
	}
	cfg, _ := s.Workspace.ProjectConfig("faro")
	if !cfg.HasPatternClip("song", "groove") {
		t.Fatal("the parts mix has no clip for it")
	}
	// the mixer mutes it like any part
	if rec := doJSON(t, h, http.MethodPatch, "/api/projects/faro/songs/song/parts/mix", map[string]any{"pattern-groove": map[string]any{"volume": 0.5, "mute": true}}); rec.Code != 200 {
		t.Fatalf("mixer: %d %s", rec.Code, rec.Body)
	}
	for _, p := range partsOf(t, s).Parts {
		if p.Part == "pattern-groove" && (p.Volume != 0.5 || !p.Mute) {
			t.Errorf("the mixer did not reach it: %+v", p)
		}
	}
	// the same render again places nothing: it is cached, the file is the one that was there and the mixer settings stay
	before, _ := os.Stat(file)
	time.Sleep(20 * time.Millisecond)
	rec = doJSON(t, h, http.MethodPost, patternsPath("/groove/render"), nil)
	var again PatternRender
	_ = json.Unmarshal(rec.Body.Bytes(), &again)
	after, _ := os.Stat(file)
	if rec.Code != 200 || !again.Cached || !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("cache: %d %+v", rec.Code, again)
	}
	cfg, _ = s.Workspace.ProjectConfig("faro")
	if cl, _ := cfg.PatternClip("song", "groove"); !cl.Mute || cl.Gain == nil || *cl.Gain != 0.5 {
		t.Errorf("rendering again lost the mixer settings: %+v", cl)
	}
}

func TestPatternRender_ChangesMakeItStaleAndRenderAgain(t *testing.T) {
	s := seededParts(t)
	lofiKit(t, s, "lofi")
	pulsed(s)
	putGroove(t, s)
	h := s.Handler()
	doJSON(t, h, http.MethodPost, patternsPath("/groove/render"), nil)
	// a change of the pattern marks the part as of an older pattern
	body := groove()
	body["to_bar"] = 2
	doJSON(t, h, http.MethodPut, patternsPath("/groove"), body)
	for _, p := range partsOf(t, s).Parts {
		if p.Part == "pattern-groove" && p.State != "stale" {
			t.Errorf("state after editing the pattern: %q", p.State)
		}
	}
	rec := doJSON(t, h, http.MethodPost, patternsPath("/groove/render"), nil)
	var ans PatternRender
	_ = json.Unmarshal(rec.Body.Bytes(), &ans)
	if rec.Code != 200 || ans.Cached || ans.Hits != 4 {
		t.Errorf("after the change: %d %+v", rec.Code, ans)
	}
	for _, p := range partsOf(t, s).Parts {
		if p.Part == "pattern-groove" && p.State != "ready" {
			t.Errorf("state after rendering: %q", p.State)
		}
	}
	// a sound of the kit replaced by another is another render, with the pattern the same
	p, err := kit.Upload(synthKick(0.5, 0.2), "kick", kit.Kick)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.kitStore().AddSound("lofi", p, true); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, h, http.MethodPost, patternsPath("/groove/render"), nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &ans)
	if rec.Code != 200 || ans.Cached {
		t.Errorf("after the sound changed: %d cached %v", rec.Code, ans.Cached)
	}
}

func TestPatternRender_LicenceIsTheStrictestOfItsSounds(t *testing.T) {
	s := seededParts(t)
	lofiKit(t, s, "lofi")
	pulsed(s)
	// the snare is one a model made
	g, ok := kit.Generated(synthSnare(0.8, 0.4), "snare", kit.Snare, "stable-audio/stable-audio-3-small-music-q8_0.gguf", "tight snare")
	if !ok {
		t.Fatal("not a clean hit")
	}
	if _, err := s.kitStore().AddSound("lofi", g, true); err != nil {
		t.Fatal(err)
	}
	putGroove(t, s)
	rec := doJSON(t, s.Handler(), http.MethodPost, patternsPath("/groove/render"), nil)
	var ans PatternRender
	_ = json.Unmarshal(rec.Body.Bytes(), &ans)
	if rec.Code != 200 || ans.Licence.Commercial != "conditions" || !strings.Contains(ans.Licence.Name, "Stability") {
		t.Fatalf("licence: %d %+v", rec.Code, ans.Licence)
	}
	byName := map[string]PatternSound{}
	for _, snd := range ans.Sounds {
		byName[snd.Sound] = snd
	}
	if byName["kick"].Origin != "uploaded" || byName["kick"].Commercial != "yes" || byName["snare"].Origin != "generated" || byName["snare"].Commercial != "conditions" {
		t.Errorf("sounds: %+v", ans.Sounds)
	}
	for _, p := range partsOf(t, s).Parts {
		if p.Part == "pattern-groove" && (p.Licence == nil || p.Licence.Commercial != "conditions") {
			t.Errorf("the part does not show it: %+v", p.Licence)
		}
	}
}

func TestPatternRender_DeletingThePatternTakesThePartOut(t *testing.T) {
	s := seededParts(t)
	lofiKit(t, s, "lofi")
	pulsed(s)
	putGroove(t, s)
	h := s.Handler()
	doJSON(t, h, http.MethodPost, patternsPath("/groove/render"), nil)
	file := filepath.Join(s.Workspace.SourcesDir("faro"), "song-pattern-groove.wav")
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	if rec := doJSON(t, h, http.MethodDelete, patternsPath("?name=groove"), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the rendered file stays: %v", err)
	}
	cfg, _ := s.Workspace.ProjectConfig("faro")
	if cfg.HasPatternClip("song", "groove") || len(cfg.Tracks[0].Patterns) != 0 {
		t.Error("the clip or the pattern stays")
	}
	for _, p := range partsOf(t, s).Parts {
		if p.Part == "pattern-groove" {
			t.Error("the part stays in the view")
		}
	}
}

func TestPatternRender_Refusals(t *testing.T) {
	// a song with no parts has no mix to join
	bare := partsServer(t, partsSongYAML)
	lofiKit(t, bare, "lofi")
	putGroove(t, bare)
	if rec := doJSON(t, bare.Handler(), http.MethodPost, patternsPath("/groove/render"), nil); rec.Code != 409 || !strings.Contains(rec.Body.String(), "split it into parts") {
		t.Errorf("no parts: %d %s", rec.Code, rec.Body)
	}

	s := seededParts(t)
	lofiKit(t, s, "lofi")
	pulsed(s)
	putGroove(t, s)
	h := s.Handler()
	if rec := doJSON(t, h, http.MethodPost, patternsPath("/ghost/render"), nil); rec.Code != 404 {
		t.Errorf("a pattern that is not there: %d", rec.Code)
	}
	// the kit lost a sound the pattern plays
	if err := s.kitStore().DeleteSound("lofi", "snare"); err != nil {
		t.Fatal(err)
	}
	if rec := doJSON(t, h, http.MethodPost, patternsPath("/groove/render"), nil); rec.Code != 422 || !strings.Contains(rec.Body.String(), "snare") {
		t.Errorf("a sound that is gone: %d %s", rec.Code, rec.Body)
	}
	// nothing that would sound
	lofiKit2 := func() {
		p, _ := kit.Upload(synthSnare(0.8, 0.4), "snare", kit.Snare)
		_, _ = s.kitStore().AddSound("lofi", p, false)
	}
	lofiKit2()
	body := groove()
	body["to_bar"] = 3
	rows := body["rows"].([]map[string]any)
	rows[0]["mute"], rows[1]["mute"] = true, true
	doJSON(t, h, http.MethodPut, patternsPath("/groove"), body)
	if rec := doJSON(t, h, http.MethodPost, patternsPath("/groove/render"), nil); rec.Code != 422 || !strings.Contains(rec.Body.String(), "plays nothing") {
		t.Errorf("muted: %d %s", rec.Code, rec.Body)
	}
	// a pattern that was not rendered cannot be mixed
	if rec := doJSON(t, h, http.MethodPatch, "/api/projects/faro/songs/song/parts/mix", map[string]any{"pattern-groove": map[string]any{"mute": true}}); rec.Code != 404 {
		t.Errorf("mixing what was not rendered: %d %s", rec.Code, rec.Body)
	}

	// a song with no beats and no tempo
	quiet := seededParts(t)
	lofiKit(t, quiet, "lofi")
	silent := runner.NewFakeRunner()
	silent.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		return runner.ScriptedResult{Stdout: kitSamples(make([]float32, 10*audiomeasure.Rate))}
	})
	quiet.MediaRunner = silent
	putGroove(t, quiet)
	if rec := doJSON(t, quiet.Handler(), http.MethodPost, patternsPath("/groove/render"), nil); rec.Code != 422 || !strings.Contains(rec.Body.String(), "no beats and no tempo") {
		t.Errorf("no grid: %d %s", rec.Code, rec.Body)
	}
	if cfg, _ := quiet.Workspace.ProjectConfig("faro"); cfg.HasPatternClip("song", "groove") {
		t.Error("a refused render left a clip in the mix")
	}
}
