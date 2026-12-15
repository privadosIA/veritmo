package workspace

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/project/export"
)

const songsYAML = `project: songs
output: {mode: music}
tracks:
  - id: night_drive
    title: Night Drive
    prompt: warm acoustic pop
    lyrics: |-
      [Verse]
      one
      two
      [Chorus]
      three
      four
`

// songsProject writes a music project with one exported song (and its manifest) and returns the project's folder.
func songsProject(t *testing.T, s *testServer, projects string) string {
	t.Helper()
	createProject(t, s, "songs")
	dir := filepath.Join(projects, "songs")
	if err := s.SaveProjectDefinition("songs", []byte(songsYAML), "save"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out", "songs")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "night_drive.mp3"), []byte("MP3DATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := export.MusicManifest{Project: "songs", Mode: "music", Tracks: []export.MusicEntry{{
		TrackID: "night_drive", Caption: "warm acoustic pop", LyricsSung: "[Verse]\none\ntwo\n[Chorus]\nthree\nfour", AudioSeconds: 60,
		SynthModel: "x", File: filepath.Join("out", "songs", "night_drive.mp3"), Title: "Night Drive",
	}}}
	b, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(out, "manifest.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestVideoclipPlan_ShotsFromTheLyricsWithFallbackPrompts(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	rec := call(s.Handler(), http.MethodPost, "/api/projects/songs/videoclip/plan", `{"track_id":"night_drive","shot_seconds":6}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var plan videoclipPlan
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Title != "Night Drive" || plan.AudioSeconds != 60 || plan.UsedAI || len(plan.Shots) < 8 {
		t.Fatalf("plan = %+v", plan)
	}
	var sum float64
	for _, sh := range plan.Shots {
		sum += sh.Seconds
		if !strings.Contains(sh.Prompt, "warm acoustic pop") {
			t.Errorf("the fallback prompt should carry the style: %q", sh.Prompt)
		}
	}
	if sum < 59.999 || sum > 60.001 {
		t.Errorf("the shots add up to %v s", sum)
	}
	if !strings.Contains(plan.SubjectPrompt, "warm acoustic pop") {
		t.Errorf("subject = %q", plan.SubjectPrompt)
	}
}

func TestVideoclipPlan_TheAssistantWritesThePicturesAndWhenItFailsTheFallbackStays(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	s.Overrides.StoryboardRun = func(_ context.Context, style, title string, shots []assist.ShotBrief, _ string) (assist.Storyboard, error) {
		sb := assist.Storyboard{Subject: "a woman with a red scarf", Prompts: make([]string, len(shots))}
		for i := range shots {
			sb.Prompts[i] = fmt.Sprintf("picture %d of the video", i+1)
		}
		sb.Prompts[2] = "" // one the model did not write
		return sb, nil
	}
	rec := call(s.Handler(), http.MethodPost, "/api/projects/songs/videoclip/plan", `{"track_id":"night_drive","ai":true}`)
	var plan videoclipPlan
	json.Unmarshal(rec.Body.Bytes(), &plan)
	if !plan.UsedAI || plan.SubjectPrompt != "a woman with a red scarf" || plan.Shots[0].Prompt != "picture 1 of the video" || !strings.Contains(plan.Shots[2].Prompt, "warm acoustic pop") {
		t.Fatalf("plan = %+v", plan.Shots[:3])
	}
	s.Overrides.StoryboardRun = func(context.Context, string, string, []assist.ShotBrief, string) (assist.Storyboard, error) {
		return assist.Storyboard{}, assist.ErrUnreachable
	}
	rec = call(s.Handler(), http.MethodPost, "/api/projects/songs/videoclip/plan", `{"track_id":"night_drive","ai":true}`)
	plan = videoclipPlan{}
	json.Unmarshal(rec.Body.Bytes(), &plan)
	if rec.Code != http.StatusOK || plan.UsedAI || len(plan.Warnings) != 1 || !strings.Contains(plan.Shots[0].Prompt, "warm acoustic pop") {
		t.Fatalf("a failing assistant must fall back with a warning: %d %+v", rec.Code, plan.Warnings)
	}
}

func TestVideoclipPlan_RefusesWhatIsNotASong(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	for _, body := range []string{`{"track_id":"nope"}`, `{"track_id":"night_drive","variant":3}`} {
		if code := call(s.Handler(), http.MethodPost, "/api/projects/songs/videoclip/plan", body).Code; code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", body, code)
		}
	}
	createProject(t, s, "plain")
	if code := call(s.Handler(), http.MethodPost, "/api/projects/plain/videoclip/plan", `{"track_id":"x"}`).Code; code != http.StatusUnprocessableEntity {
		t.Errorf("a project that is not music: %d", code)
	}
}

const videoclipYAML = `project: clip
output: {mode: video, file: out/clip.mp4}
defaults:
  voice: voices/v.onnx
  model: models/m.safetensors
  resolution: 1280x704
  sampler: euler
  steps: 8
  fps: 24
bgm: {file: song.mp3, volume: 1, ducking: false}
scenes:
  - id: a
    prompt: a road at dawn
    silence_seconds: 6
`

func TestVideoclipCreate_BuildsTheProjectWithTheSongAsItsSoundtrack(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	body, _ := json.Marshal(map[string]any{"track_id": "night_drive", "id": "night-clip", "yaml": videoclipYAML})
	rec := call(s.Handler(), http.MethodPost, "/api/projects/songs/videoclip", string(body))
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if b, err := os.ReadFile(filepath.Join(projects, "night-clip", "sources", "song.mp3")); err != nil || string(b) != "MP3DATA" {
		t.Errorf("the song was not copied into the sources: %v %q", err, b)
	}
	if _, err := os.Stat(filepath.Join(projects, "night-clip", "scenes.yaml")); err != nil {
		t.Error("scenes.yaml missing")
	}
	// the original is untouched, and a second creation never overwrites
	if _, err := os.Stat(filepath.Join(projects, "songs", "out", "songs", "night_drive.mp3")); err != nil {
		t.Error("the song was moved instead of copied")
	}
	if code := call(s.Handler(), http.MethodPost, "/api/projects/songs/videoclip", string(body)).Code; code != http.StatusConflict {
		t.Errorf("second creation: %d", code)
	}
}

func TestVideoclipCreate_RefusesWhatIsNotAVideoWithTheSongAndLeavesNothingBehind(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	cases := map[string]string{
		"no soundtrack":       strings.Replace(videoclipYAML, "bgm: {file: song.mp3, volume: 1, ducking: false}\n", "", 1),
		"wrong extension":     strings.Replace(videoclipYAML, "song.mp3", "song.wav", 1),
		"not a valid project": "project: x\noutput: {mode: video}\n",
	}
	for name, y := range cases {
		body, _ := json.Marshal(map[string]any{"track_id": "night_drive", "id": "bad", "yaml": y})
		if code := call(s.Handler(), http.MethodPost, "/api/projects/songs/videoclip", string(body)).Code; code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", name, code)
		}
		if _, err := os.Stat(filepath.Join(projects, "bad")); err == nil {
			t.Errorf("%s: a half-made project stayed", name)
		}
	}
}

// pcm builds mono f32 samples at the rate the server decodes to: quiet until `loudAt` seconds, loud after.
func pcm(total, loudAt float64) []byte {
	n := int(total * PeaksRate)
	out := make([]byte, n*4)
	for i := 0; i < n; i++ {
		v := float32(0.1)
		if float64(i)/PeaksRate >= loudAt {
			v = 0.5
		}
		binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(v))
	}
	return out
}

func TestVideoclipPlan_TheCutsFollowTheChangeOfTheSong(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	// the text puts the chorus at 30 s; the song gets louder at 34 s
	fakePeaks(t, s, pcm(60, 34), nil)
	rec := call(s.Handler(), http.MethodPost, "/api/projects/songs/videoclip/plan", `{"track_id":"night_drive","shot_seconds":6}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var plan videoclipPlan
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Sections != 2 || plan.AlignedCuts != 1 {
		t.Fatalf("sections %d, aligned cuts %d", plan.Sections, plan.AlignedCuts)
	}
	for _, sh := range plan.Shots {
		if sh.Section == "Chorus" {
			if sh.Start < 33.5 || sh.Start > 34.5 {
				t.Fatalf("the chorus starts at %.2f s, want about 34", sh.Start)
			}
			return
		}
	}
	t.Fatal("no chorus shot")
}

func TestVideoclipPlan_WithoutFFmpegTheCutsFollowTheTextAlone(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	s.look = func(string) (string, error) { return "", fmt.Errorf("not found") }
	rec := call(s.Handler(), http.MethodPost, "/api/projects/songs/videoclip/plan", `{"track_id":"night_drive","shot_seconds":6}`)
	var plan videoclipPlan
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s %v", rec.Code, rec.Body, err)
	}
	if plan.AlignedCuts != 0 || plan.Sections != 2 {
		t.Fatalf("aligned %d sections %d", plan.AlignedCuts, plan.Sections)
	}
}

// heardSong is the timing of the 60 s song of songsProject as a piece heard it: a four-word line every 3.4 s from 2 s on.
func heardSong() SongTiming {
	t := videoclip.Timing{Sections: []videoclip.Span{{Tag: "Verse", Start: 0, End: 30}, {Tag: "Chorus", Start: 30, End: 60}}}
	for b := 0.0; b < 60; b += 0.5 {
		t.Beats = append(t.Beats, b)
	}
	for l := 0; l < 16; l++ {
		at := 2 + float64(l)*3.4
		for i := 0; i < 4; i++ {
			t.Words = append(t.Words, videoclip.Word{Text: fmt.Sprintf("l%dw%d", l, i), Start: at + float64(i)*0.6, End: at + float64(i)*0.6 + 0.5, Line: l})
		}
	}
	return SongTiming{Timing: t, Piece: "piece-night", Source: "heard-voice"}
}

func planOf(t *testing.T, s *testServer, body string) videoclipPlan {
	t.Helper()
	rec := call(s.Handler(), http.MethodPost, "/api/projects/songs/videoclip/plan", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var plan videoclipPlan
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestVideoclipPlan_TheCutsFollowTheWordsHeardInTheSong(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	var asked [3]any
	s.SetSongTiming(func(project, track string, variant int) (SongTiming, bool) {
		asked = [3]any{project, track, variant}
		return heardSong(), true
	})
	plan := planOf(t, s, `{"track_id":"night_drive"}`)
	if asked != [3]any{"songs", "night_drive", 0} {
		t.Fatalf("the timing was asked for %v", asked)
	}
	c := plan.Cut
	if c.By != cutBySongMap || c.Piece != "piece-night" || c.WordsSource != "heard-voice" || c.ClipSeconds != 5 || c.MinSeconds != 4 || c.MaxSeconds != 8 || c.Note != "" || c.Hear != "" {
		t.Fatalf("cut = %+v", c)
	}
	if plan.AlignedCuts != 0 {
		t.Errorf("aligned cuts %d: those are the estimate's", plan.AlignedCuts)
	}
	var sum float64
	sung := 0
	for i, sh := range plan.Shots {
		sum += sh.Seconds
		if sh.Seconds > c.MaxSeconds+1e-6 || (sh.Seconds < c.MinSeconds-1e-6 && i < len(plan.Shots)-1) {
			t.Errorf("shot %d lasts %.2f s, outside %.0f to %.0f", i+1, sh.Seconds, c.MinSeconds, c.MaxSeconds)
		}
		sung += len(sh.Words)
		if i > 0 && sh.Cut == "" {
			t.Errorf("shot %d does not say how it was cut", i+1)
		}
		for _, w := range sh.Words {
			if w.Start < sh.Start-1e-6 || w.Start >= sh.Start+sh.Seconds+1e-6 {
				t.Errorf("shot %d holds %s sung at %.2f outside it", i+1, w.Text, w.Start)
			}
		}
		if len(sh.Words) > 0 && len(sh.Lines) == 0 {
			t.Errorf("shot %d has words and no lines", i+1)
		}
	}
	if math.Abs(sum-60) > 1e-6 || sung != 64 {
		t.Fatalf("the shots add up to %v s and hold %d words", sum, sung)
	}
	if plan.Shots[0].Section != "Verse" || plan.Shots[len(plan.Shots)-1].Section != "Chorus" {
		t.Errorf("sections: %q ... %q", plan.Shots[0].Section, plan.Shots[len(plan.Shots)-1].Section)
	}
}

func TestVideoclipPlan_WithoutHeardWordsItIsTheEstimateAndSaysHowToHearThem(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	for name, hook := range map[string]SongTimingFunc{
		"no hook":   nil,
		"no timing": func(string, string, int) (SongTiming, bool) { return SongTiming{}, false },
	} {
		s.SetSongTiming(hook)
		plan := planOf(t, s, `{"track_id":"night_drive","shot_seconds":6}`)
		if plan.Cut.By != cutByEstimate || plan.Cut.Note == "" || !strings.Contains(plan.Cut.Hear, "/transcribe") || plan.Cut.Piece != "" {
			t.Errorf("%s: cut = %+v", name, plan.Cut)
		}
		if len(plan.Shots) < 8 || len(plan.Shots[0].Words) != 0 || plan.Shots[0].Cut != "" {
			t.Errorf("%s: the estimate carries no words: %+v", name, plan.Shots[0])
		}
	}
}

func TestVideoclipPlan_TheUserSetsTheLimitsAndTheEngineSplitsLongShotsForTheModel(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	s.SetSongTiming(func(string, string, int) (SongTiming, bool) { return heardSong(), true })
	for _, c := range []struct {
		body              string
		min, max, maxPart float64
	}{
		{`{"track_id":"night_drive"}`, 4, 8, 4.2},                                         // wan: a clip of 5 s less the fade
		{`{"track_id":"night_drive","min_seconds":3,"max_seconds":5}`, 3, 5, 4.2},         // the user's limits
		{`{"track_id":"night_drive","engine":"animatediff"}`, 4, 8, 3.2},                  // a shorter clip
		{`{"track_id":"night_drive","clip_seconds":7,"engine":"animatediff"}`, 4, 8, 6.2}, // the clip given wins over the engine's
	} {
		plan := planOf(t, s, c.body)
		if plan.Cut.MinSeconds != c.min || plan.Cut.MaxSeconds != c.max {
			t.Errorf("%s: limits %v-%v", c.body, plan.Cut.MinSeconds, plan.Cut.MaxSeconds)
		}
		split := 0
		for _, sh := range plan.Shots {
			if sh.Seconds > c.max+1e-6 {
				t.Errorf("%s: a shot lasts %.2f s", c.body, sh.Seconds)
			}
			if len(sh.ModelParts) == 0 {
				if sh.Seconds > c.maxPart+1e-6 {
					t.Errorf("%s: a shot of %.2f s has no parts for the model", c.body, sh.Seconds)
				}
				continue
			}
			split++
			var sum float64
			for _, p := range sh.ModelParts {
				sum += p.Seconds
				if p.Seconds > c.maxPart+1e-6 {
					t.Errorf("%s: a part lasts %.2f s", c.body, p.Seconds)
				}
			}
			if math.Abs(sum-sh.Seconds) > 1e-6 {
				t.Errorf("%s: the parts add up to %.2f of %.2f", c.body, sum, sh.Seconds)
			}
		}
		if split != plan.Cut.SplitForModel {
			t.Errorf("%s: %d shots have parts, the plan says %d", c.body, split, plan.Cut.SplitForModel)
		}
	}
}

func TestVideoclipPlan_WordsThatCannotBeUsedFallBackToTheEstimateSayingWhy(t *testing.T) {
	s, projects := newProjectsServer(t)
	songsProject(t, s, projects)
	s.SetSongTiming(func(string, string, int) (SongTiming, bool) { return heardSong(), true })
	// a crossfade of 5.5 s leaves nothing of a 5 s clip
	plan := planOf(t, s, `{"track_id":"night_drive","shot_seconds":6,"transition_seconds":5.5}`)
	if plan.Cut.By != cutByEstimate || !strings.Contains(plan.Cut.Note, "could not be used") || len(plan.Shots) == 0 {
		t.Fatalf("cut = %+v", plan.Cut)
	}
}
