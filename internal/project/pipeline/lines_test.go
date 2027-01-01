package pipeline

import (
	"os"
	"strings"
	"testing"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

func linesProject(t *testing.T) *config.Config {
	t.Helper()
	chdirTemp(t)
	if err := os.WriteFile("m.safetensors", []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"luna.onnx", "luna.onnx.json", "teo.onnx", "teo.onnx.json"} {
		if err := os.WriteFile(f, []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	seed := 3
	cfg := &config.Config{
		Project:  "film",
		Output:   config.Output{File: "out/film.mp4"},
		Defaults: config.Defaults{Model: "m.safetensors", Voice: "luna.onnx", Resolution: "512x512", Sampler: "euler", Steps: 4, FPS: 24},
		Scenes: []config.Scene{
			{ID: "talk", Prompt: "two people talk", Speed: 1, Seed: &seed, Lines: []config.SceneLine{
				{Voice: "luna.onnx", Who: "Luna", Text: "Who left this at the door?"},
				{Voice: "teo.onnx", Who: "Teo", Text: "I do not know, open it."},
			}},
			// the same two lines in another scene: the store has them already
			{ID: "again", Prompt: "two people talk again", Speed: 1, Seed: &seed, Lines: []config.SceneLine{
				{Voice: "luna.onnx", Text: "Who left this at the door?"},
				{Voice: "teo.onnx", Text: "I do not know, open it."},
			}},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	return cfg
}

func linesRunner() *runner.FakeRunner {
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		switch inv.Name {
		case "ffprobe":
			path := inv.Args[len(inv.Args)-1]
			switch {
			case strings.HasSuffix(path, "line_talk_00.wav"), strings.HasSuffix(path, "line_again_00.wav"):
				return runner.ScriptedResult{Stdout: []byte(`{"format":{"duration":"2.1"}}`)}
			case strings.Contains(path, "line_"):
				return runner.ScriptedResult{Stdout: []byte(`{"format":{"duration":"1.4"}}`)}
			}
			return runner.ScriptedResult{Stdout: []byte(`{"format":{"duration":"4.5"}}`)}
		case "piper":
			return runner.ScriptedResult{Stdout: []byte("RIFF....WAVE")}
		}
		return runner.ScriptedResult{}
	})
	return fr
}

func TestLines_EachLineWithItsVoiceLaidOneAfterAnother(t *testing.T) {
	cfg := linesProject(t)
	m := &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	fr := linesRunner()
	buf, err := runAnimateVideo(t, cfg, fr, m)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(phasesOf(buf, "talk"), " "); got != "tts probe render clip" {
		t.Errorf("phases of a scene with lines = %q", got)
	}
	var voices []string
	var mixes []string
	for _, c := range fr.Calls() {
		joined := strings.Join(c.Args, " ")
		switch {
		case c.Name == "piper":
			voices = append(voices, c.Args[indexOf(c.Args, "--model")+1])
		case c.Name == "ffmpeg" && strings.Contains(joined, "concat=n=2"):
			mixes = append(mixes, joined)
		}
	}
	// the second scene has the same lines: they come from the store, so the voices speak each line once
	if strings.Join(voices, " ") != "luna.onnx teo.onnx" {
		t.Errorf("voices spoken = %v: each line is spoken once, with its own voice", voices)
	}
	if len(mixes) != 2 {
		t.Fatalf("the lines of each scene are laid on its audio: %d mixes", len(mixes))
	}
	// Luna 2.1 s, then Teo 1.4 s: 0.4 s of silence after Luna and 0.6 s after Teo
	if !strings.Contains(mixes[0], "apad=pad_dur=0.400[a0]") || !strings.Contains(mixes[0], "apad=pad_dur=0.600[a1]") || !strings.HasSuffix(mixes[0], "cache/scene_talk.wav") {
		t.Errorf("mix = %s", mixes[0])
	}
	if !strings.Contains(mixes[0], "-i tmp/line_talk_00.wav -i tmp/line_talk_01.wav") {
		t.Errorf("the lines are in order: %s", mixes[0])
	}
	// a second run with nothing changed does no speaking and no mix
	fr2 := linesRunner()
	if _, err := runAnimateVideo(t, cfg, fr2, m); err != nil {
		t.Fatal(err)
	}
	for _, c := range fr2.Calls() {
		if c.Name == "piper" || (c.Name == "ffmpeg" && strings.Contains(strings.Join(c.Args, " "), "concat=n=2")) {
			t.Errorf("a cached scene is not spoken again: %s %v", c.Name, c.Args)
		}
	}
}

func TestLines_AudioHashFollowsTheLinesNotTheLabel(t *testing.T) {
	cfg := &config.Config{Defaults: config.Defaults{Voice: "a.onnx"}}
	s := config.Scene{ID: "s", Speed: 1, Lines: []config.SceneLine{{Text: "hi", Who: "Luna"}}}
	h := SceneAudioHash(cfg, s)
	s.Lines[0].Who = "Teo"
	if SceneAudioHash(cfg, s) != h {
		t.Error("who says a line is a label: it changes no sound")
	}
	s.Lines[0].Voice = "b.onnx"
	if SceneAudioHash(cfg, s) == h {
		t.Error("another voice is another audio")
	}
	// a narrated scene keeps the hash it always had
	n := config.Scene{ID: "n", Speed: 1, TTSText: "hi"}
	if SceneAudioHash(cfg, n) != cache.AudioHash(cache.AudioParams{Text: "hi", Speed: 1, Voice: "a.onnx"}) {
		t.Error("the hash of a narrated scene changed")
	}
}

func indexOf(a []string, v string) int {
	for i, s := range a {
		if s == v {
			return i
		}
	}
	return -1
}

// A scene that gives no speed is spoken at the voice's own pace, with lines or with tts_text.
func TestLines_NoSpeedIsTheVoicesOwnPace(t *testing.T) {
	cfg := linesProject(t)
	cfg.Scenes[0].Speed = 0
	cfg.Scenes[1].Speed, cfg.Scenes[1].Lines, cfg.Scenes[1].TTSText = 0, nil, "a narrated scene"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	fr := linesRunner()
	if _, err := runAnimateVideo(t, cfg, fr, &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}); err != nil {
		t.Fatal(err)
	}
	spoken := 0
	for _, c := range fr.Calls() {
		if c.Name != "piper" {
			continue
		}
		spoken++
		if i := indexOf(c.Args, "--length_scale"); i >= 0 && c.Args[i+1] != "1" && c.Args[i+1] != "1.000" {
			t.Errorf("length scale = %s", c.Args[i+1])
		}
	}
	if spoken != 3 {
		t.Errorf("piper ran %d times, want 3", spoken)
	}
	// the same audio as speed: 1
	one := cfg.Scenes[0]
	one.Speed = 1
	if SceneAudioHash(cfg, cfg.Scenes[0]) != SceneAudioHash(cfg, one) {
		t.Error("no speed and speed 1 are the same sound")
	}
}
