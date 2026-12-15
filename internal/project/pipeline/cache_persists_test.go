package pipeline

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

// The cache does not depend on a debugging option: a run that does not keep tmp/ leaves cache/ for the next, which makes again only what changed.
func TestTheCacheLastsBetweenRunsThatDoNotKeepTmp(t *testing.T) {
	chdirTemp(t)
	if err := os.WriteFile("m.safetensors", []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	seed := 42
	cfg := &config.Config{
		Project:    "demo",
		OutputFile: "out/demo.mp4",
		Defaults:   config.Defaults{Model: "m.safetensors", Voice: writeVoice(t), Resolution: "1280x720", Sampler: "euler", Steps: 30, FPS: 30},
		Scenes: []config.Scene{
			{ID: "intro", Prompt: "a city", Seed: &seed, TTSText: "Welcome to the city.", Speed: 1.0},
			{ID: "outro", Prompt: "a sunset", Seed: &seed, TTSText: "Goodbye.", Speed: 1.0},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		switch inv.Name {
		case "ffprobe":
			return runner.ScriptedResult{Stdout: []byte(`{"format":{"duration":"2.5"}}`)}
		case "piper":
			return runner.ScriptedResult{Stdout: []byte("RIFF....WAVE")}
		case "sd", "ffmpeg":
			out := inv.Args[len(inv.Args)-1]
			for i, a := range inv.Args {
				if a == "-o" && i+1 < len(inv.Args) {
					out = inv.Args[i+1]
				}
			}
			os.MkdirAll(filepath.Dir(out), 0o755)
			os.WriteFile(out, []byte("x"), 0o644)
		}
		return runner.ScriptedResult{}
	})
	run := func() (calls []string) {
		before := len(fr.Calls())
		var buf bytes.Buffer
		if _, err := Run(context.Background(), cfg, Options{Runner: fr}, events.New(&buf, true)); err != nil { // KeepTmp is false
			t.Fatalf("%v\n%s", err, buf.String())
		}
		for _, c := range fr.Calls()[before:] {
			calls = append(calls, c.Name+" "+strings.Join(c.Args, " "))
		}
		return calls
	}
	count := func(calls []string, name, part string) (n int) {
		for _, c := range calls {
			if strings.HasPrefix(c, name+" ") && strings.Contains(c, part) {
				n++
			}
		}
		return
	}

	first := run()
	if count(first, "sd", "-o cache/scene_intro.png") != 1 || count(first, "sd", "-o cache/scene_outro.png") != 1 {
		t.Fatalf("the first run draws both pictures in cache/: %v", first)
	}
	if _, err := os.Stat("tmp"); !os.IsNotExist(err) {
		t.Errorf("a run that does not keep tmp/ deletes it: %v", err)
	}
	if _, err := os.Stat("cache/manifest.json"); err != nil {
		t.Fatalf("the manifest stays in cache/: %v", err)
	}

	second := run()
	if n := count(second, "sd", "") + count(second, "piper", ""); n != 0 {
		t.Errorf("the second run, with nothing changed, makes %d pictures or narrations again: %v", n, second)
	}
	for _, c := range second {
		if strings.Contains(c, "cache/scene_") && strings.Contains(c, "-y") && strings.Contains(c, "-loop") {
			t.Errorf("the second run makes a clip again: %s", c)
		}
	}

	cfg.Scenes[1].Prompt = "a sunrise"
	third := run()
	if count(third, "sd", "-o cache/scene_outro.png") != 1 || count(third, "sd", "") != 1 {
		t.Errorf("changing one scene draws that picture and no other: %v", third)
	}
	if count(third, "piper", "") != 0 {
		t.Errorf("the narration did not change: %v", third)
	}
}
