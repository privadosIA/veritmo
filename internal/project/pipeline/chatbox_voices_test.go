package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/speech/chatbox"
	"veritmo/internal/speech/tts"
)

// copyingRunner is the command runner of the test: the conversion of a clip that the router asks of ffmpeg copies it, everything else is the fake's.
type copyingRunner struct{ runner.CommandRunner }

func (c copyingRunner) Run(ctx context.Context, name string, args []string, opts ...runner.Option) ([]byte, error) {
	if name == "ffmpeg" && strings.Contains(args[len(args)-1], "vt-chatbox-say-") {
		in := ""
		for i, a := range args {
			if a == "-i" {
				in = args[i+1]
			}
		}
		data, err := os.ReadFile(in)
		if err != nil {
			return nil, err
		}
		return nil, os.WriteFile(args[len(args)-1], data, 0o644)
	}
	return c.CommandRunner.Run(ctx, name, args, opts...)
}

func TestChatboxVoices_ASceneIsSpokenByTheServiceOnceAndMixedWithPiper(t *testing.T) {
	chdirTemp(t)
	for _, f := range []string{"m.safetensors", "luna.onnx", "luna.onnx.json"} {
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
			{ID: "narr", Prompt: "a pier", Speed: 1, Seed: &seed, TTSText: "Fuerte eres.", Voice: "chatbox:marta@qwen3"},
			{ID: "talk", Prompt: "two people talk", Speed: 1, Seed: &seed, Lines: []config.SceneLine{
				{Voice: "chatbox:marta@qwen3", Who: "Marta", Text: "Hola."},
				{Voice: "luna.onnx", Who: "Luna", Text: "Adios."},
			}},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("a Chatbox voice needs no file: %v", err)
	}

	var asked atomic.Int32
	var last map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		_ = json.NewDecoder(r.Body).Decode(&last)
		_, _ = w.Write([]byte("RIFFmarta"))
	}))
	defer srv.Close()

	oldRev := tts.Revision
	defer func() { tts.Revision = oldRev }()
	rev := "one.7"
	tts.Revision = func(v string) string {
		if tts.IsChatbox(v) {
			return rev
		}
		return ""
	}

	m := &cache.Manifest{Scenes: map[string]cache.SceneEntry{}}
	run := func() (*runner.FakeRunner, *bytes.Buffer, error) {
		fr := linesRunner()
		router := chatbox.Router{Inner: copyingRunner{fr}, Client: func(context.Context) (*chatbox.Client, error) { return &chatbox.Client{BaseURL: srv.URL}, nil },
			Seed: func(string) uint64 { return 7 }}
		var buf bytes.Buffer
		_, err := runVideo(context.Background(), cfg, events.New(&buf, true), router,
			ttsRunnerAdapter{r: router}, assembleRunnerAdapter{r: router},
			m, cache.NewOnlyFilter(""), false, []string{"CUDA_VISIBLE_DEVICES=1"}, "tmp", "", nil, nil)
		return fr, &buf, err
	}

	fr, _, err := run()
	if err != nil {
		t.Fatal(err)
	}
	if asked.Load() != 2 || last["engine"] != "qwen3" || last["seed"] != float64(7) {
		t.Errorf("the service spoke the narration and the first line, with the engine and the seed of the voice: asked %d %v", asked.Load(), last)
	}
	piper := 0
	for _, c := range fr.Calls() {
		if c.Name == "piper" {
			piper++
			if got := c.Args[indexOf(c.Args, "--model")+1]; got != "luna.onnx" {
				t.Errorf("Piper is asked only for its own voice: %s", got)
			}
		}
	}
	if piper != 1 {
		t.Errorf("Piper spoke the line that is its own: %d", piper)
	}

	// nothing changed: nothing is spoken again
	asked.Store(0)
	if _, _, err := run(); err != nil || asked.Load() != 0 {
		t.Errorf("a second run speaks nothing: %v asked %d", err, asked.Load())
	}
	// the clip of the voice was replaced: its revision changes and what it said is said again
	rev = "two.7"
	if _, _, err := run(); err != nil || asked.Load() != 2 {
		t.Errorf("a replaced voice is spoken again: %v asked %d", err, asked.Load())
	}
}

func TestChatboxVoices_ASecondSpeakerOfAClonedVoiceIsAConfigError(t *testing.T) {
	chdirTemp(t)
	_ = os.WriteFile("m.safetensors", []byte("stub"), 0o644)
	seed, sp := 3, 1
	cfg := &config.Config{
		Project:  "film",
		Output:   config.Output{File: "out/film.mp4"},
		Defaults: config.Defaults{Model: "m.safetensors", Resolution: "512x512", Sampler: "euler", Steps: 4, FPS: 24},
		Scenes:   []config.Scene{{ID: "a", Prompt: "p", Speed: 1, Seed: &seed, TTSText: "hola", Voice: "chatbox:marta", Speaker: &sp}},
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "one speaker") {
		t.Errorf("a cloned voice has one speaker: %v", err)
	}
	cfg.Scenes[0].Speaker = nil
	cfg.Scenes[0].Voice = "chatbox:Marta"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "no valid id") {
		t.Errorf("a badly written name: %v", err)
	}
}
