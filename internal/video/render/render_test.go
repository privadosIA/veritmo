package render

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"veritmo/internal/platform/agegate/gatetest"
	"veritmo/internal/platform/cache"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

func TestParseResolution(t *testing.T) {
	w, h, err := ParseResolution("1280x720")
	if err != nil {
		t.Fatalf("ParseResolution() error = %v, want nil", err)
	}
	if w != 1280 || h != 720 {
		t.Fatalf("ParseResolution() = (%d, %d), want (1280, 720)", w, h)
	}

	if _, _, err := ParseResolution("bogus"); err == nil {
		t.Fatal("ParseResolution(\"bogus\") error = nil, want non-nil")
	}
}

func TestBuildArgs_OmitsNegativePromptWhenEmpty(t *testing.T) {
	args, err := BuildArgs(Model{Checkpoint: "model.safetensors"}, "a cat", "", 42, "512x512", "euler", 20, "out.png")
	if err != nil {
		t.Fatalf("BuildArgs() error = %v, want nil", err)
	}
	for _, a := range args {
		if a == Flags.NegativePrompt {
			t.Fatalf("args contain %q despite empty negative prompt: %v", Flags.NegativePrompt, args)
		}
	}
}

func TestBuildArgs_IncludesAllFlags(t *testing.T) {
	args, err := BuildArgs(Model{Checkpoint: "model.safetensors"}, "a cat", "blurry", 42, "512x768", "dpmpp_2m", 30, "out.png")
	if err != nil {
		t.Fatalf("BuildArgs() error = %v, want nil", err)
	}
	want := []string{
		Flags.Model, "model.safetensors",
		Flags.Prompt, "a cat",
		Flags.NegativePrompt, "blurry",
		Flags.Seed, "42",
		Flags.SamplingMethod, "dpmpp_2m",
		Flags.Steps, "30",
		Flags.Width, "512",
		Flags.Height, "768",
		Flags.Output, "out.png",
	}
	if len(args) != len(want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("args[%d] = %q, want %q", i, args[i], want[i])
		}
	}
}

func TestRun_UsesUnsetSeedSentinelWhenSceneSeedIsNil(t *testing.T) {
	fr := runner.NewFakeRunner()
	scene := config.Scene{ID: "s1", Prompt: "a cat"}
	defaults := config.Defaults{Model: "model.safetensors", Resolution: "512x512", Sampler: "euler", Steps: 20}

	if err := Run(context.Background(), fr, scene, defaults, "out.png", nil, gatetest.Everything()); err != nil {
		t.Fatalf("Run(, gatetest.Everything()) error = %v, want nil", err)
	}

	calls := fr.Calls()
	if len(calls) != 1 {
		t.Fatalf("got %d invocations, want 1", len(calls))
	}
	if calls[0].Name != Binary {
		t.Fatalf("binary = %q, want %q", calls[0].Name, Binary)
	}
	foundSeed := false
	for i, a := range calls[0].Args {
		if a == Flags.Seed && i+1 < len(calls[0].Args) {
			foundSeed = true
			if calls[0].Args[i+1] != "-1" {
				t.Fatalf("seed = %q, want %q", calls[0].Args[i+1], "-1")
			}
		}
	}
	if !foundSeed {
		t.Fatalf("args missing seed flag: %v", calls[0].Args)
	}
}

func TestRun_PassesEnvOverrides(t *testing.T) {
	fr := runner.NewFakeRunner()
	scene := config.Scene{ID: "s1", Prompt: "a cat"}
	defaults := config.Defaults{Model: "model.safetensors", Resolution: "512x512", Sampler: "euler", Steps: 20}

	if err := Run(context.Background(), fr, scene, defaults, "out.png", []string{"CUDA_VISIBLE_DEVICES=1"}, gatetest.Everything()); err != nil {
		t.Fatalf("Run(, gatetest.Everything()) error = %v, want nil", err)
	}

	calls := fr.Calls()
	if len(calls) != 1 || len(calls[0].Env) != 1 || calls[0].Env[0] != "CUDA_VISIBLE_DEVICES=1" {
		t.Fatalf("env = %v, want [CUDA_VISIBLE_DEVICES=1]", calls[0].Env)
	}
}

func TestRun_PropagatesRunnerError(t *testing.T) {
	fr := runner.NewFakeRunner()
	fr.Script(runner.ScriptedResult{Err: errBoom})
	scene := config.Scene{ID: "s1", Prompt: "a cat"}
	defaults := config.Defaults{Model: "m", Resolution: "512x512", Sampler: "euler", Steps: 1}

	if err := Run(context.Background(), fr, scene, defaults, "out.png", nil, gatetest.Everything()); err == nil {
		t.Fatal("Run(, gatetest.Everything()) error = nil, want non-nil")
	}
}

var errBoom = &boomError{}

type boomError struct{}

func (*boomError) Error() string { return "exit status 1 (stderr: boom)" }

func TestEditResolution_KeepsTheShapeOfThePictureInTheAskedPixels(t *testing.T) {
	cases := []struct {
		w, h  int
		asked string
		want  string
	}{
		{1920, 1080, "1024x576", "1024x576"},
		{960, 1367, "1024x576", "640x912"},
		{1000, 1000, "1024x576", "768x768"},
		{500, 100, "1024x576", "1680x336"},
		{0, 0, "1024x576", "1024x576"},
	}
	for _, c := range cases {
		got, err := EditResolution(c.w, c.h, c.asked)
		if err != nil || got != c.want {
			t.Errorf("EditResolution(%d, %d, %s) = %q, %v; want %q", c.w, c.h, c.asked, got, err, c.want)
		}
	}
	if _, err := EditResolution(100, 100, "bad"); err == nil {
		t.Error("a bad resolution must be an error")
	}
}

const sdLoadOutput = "[I] loading tensors completed, taking 0.20s (read: 0.04s)\n[I] loading tensors completed, taking 1.20s (read: 0.65s)\n[I] sampling completed, taking 4.34s\n"

func TestRunVariant_ReportsTheModelLoadSdSays(t *testing.T) {
	fr := runner.NewFakeRunner()
	fr.Script(runner.ScriptedResult{Stdout: []byte(sdLoadOutput)})
	res, err := RunVariant(context.Background(), fr, config.Scene{ID: "a", Prompt: "a cat"}, config.Defaults{Model: "m.safetensors", Resolution: "512x512", Sampler: "euler", Steps: 5}, 0, 1, "a.png", nil, gatetest.Everything())
	if err != nil {
		t.Fatal(err)
	}
	if res.LoadMs != 1400 {
		t.Errorf("LoadMs = %d, want 1400", res.LoadMs)
	}
}

func TestRunVariant_LoadIsZeroWhenSdSaysNothing(t *testing.T) {
	fr := runner.NewFakeRunner()
	res, err := RunVariant(context.Background(), fr, config.Scene{ID: "a", Prompt: "a cat"}, config.Defaults{Model: "m.safetensors", Resolution: "512x512", Sampler: "euler", Steps: 5}, 0, 1, "a.png", nil, gatetest.Everything())
	if err != nil || res.LoadMs != 0 {
		t.Errorf("res = %+v, err = %v; want LoadMs 0 and no error", res, err)
	}
}

func TestRunVariant_AddsTheLoadOfEveryAttemptWhenTheCardRunsOut(t *testing.T) {
	fr := runner.NewFakeRunner()
	fr.Script(
		runner.ScriptedResult{Stdout: []byte("[I] loading tensors completed, taking 1.00s\n"), Err: errors.New("sd: CUDA error: out of memory")},
		runner.ScriptedResult{Stdout: []byte("[I] loading tensors completed, taking 2.00s\n")},
	)
	res, err := RunVariant(context.Background(), fr, config.Scene{ID: "a", Prompt: "a cat"}, config.Defaults{Model: "m.safetensors", Resolution: "1024x1024", Sampler: "euler", Steps: 5}, 0, 1, "a.png", nil, gatetest.Everything())
	if err != nil {
		t.Fatal(err)
	}
	if res.LoadMs != 3000 || len(fr.Calls()) != 2 {
		t.Errorf("LoadMs = %d over %d calls, want 3000 over 2", res.LoadMs, len(fr.Calls()))
	}
}

// The low-VRAM mode adds the flags of the mode once, and a model that always runs with some of them does not get them twice.
func TestTheLowVRAMModeAddsItsFlagsOnce(t *testing.T) {
	has := func(args []string, f string) int {
		n := 0
		for _, a := range args {
			if a == f {
				n++
			}
		}
		return n
	}
	plain, _ := BuildArgs(Model{Checkpoint: "m.safetensors"}, "p", "", 1, "512x512", "euler", 10, "o.png")
	for _, f := range []string{Flags.OffloadToCPU, Flags.ClipOnCPU, Flags.VAETiling, Flags.VAEOnCPU} {
		if has(plain, f) != 0 {
			t.Errorf("a normal run has %s", f)
		}
	}
	low, _ := BuildArgs(Model{Checkpoint: "m.safetensors", LowVRAM: true}, "p", "", 1, "512x512", "euler", 10, "o.png")
	for _, f := range []string{Flags.OffloadToCPU, Flags.ClipOnCPU, Flags.VAETiling} {
		if has(low, f) != 1 {
			t.Errorf("the low mode has %s %d times", f, has(low, f))
		}
	}
	if has(low, Flags.VAEOnCPU) != 0 {
		t.Error("the VAE is on the CPU only when it is asked for")
	}
	video, _ := BuildArgs(Model{Checkpoint: "m.safetensors", LowVRAM: true, VAEOnCPU: true}, "p", "", 1, "512x512", "euler", 10, "o.png")
	if has(video, Flags.VAEOnCPU) != 1 {
		t.Error("--vae-on-cpu was asked for")
	}
	// the Qwen edit family already runs with the offload and the tiles
	qwen, _ := BuildArgs(Model{Set: &config.ModelSet{DiffusionModel: "d", VAE: "v", LLM: "l", LLMVision: "lv", Edit: true}, LowVRAM: true}, "p", "", 1, "512x512", "euler", 10, "o.png")
	for _, f := range []string{Flags.OffloadToCPU, Flags.VAETiling, Flags.ClipOnCPU} {
		if has(qwen, f) != 1 {
			t.Errorf("the Qwen edit model has %s %d times", f, has(qwen, f))
		}
	}
}

func TestRunVariant_LoRAsAreTagsInThePromptWithTheirTriggersFirstAndTheirFolder(t *testing.T) {
	fr := runner.NewFakeRunner()
	w := 0.6
	scene := config.Scene{ID: "s1", Prompt: "a cat"}
	defaults := config.Defaults{Model: "model.safetensors", Resolution: "512x512", Sampler: "euler", Steps: 20,
		LoRAs: []config.LoRA{{File: "models/loras/a.safetensors", Trigger: "ohwx"}, {File: "models/loras/b.safetensors", Weight: &w}}}
	if _, err := RunVariant(context.Background(), fr, scene, defaults, 0, 5, "out.png", nil, gatetest.Everything()); err != nil {
		t.Fatal(err)
	}
	args := fr.Calls()[0].Args
	prompt, dir := "", ""
	for i, a := range args {
		switch a {
		case Flags.Prompt:
			prompt = args[i+1]
		case Flags.LoRADir:
			dir = args[i+1]
		}
	}
	if prompt != "ohwx a cat <lora:a:1> <lora:b:0.6>" || filepath.ToSlash(dir) != "models/loras" {
		t.Errorf("prompt %q, lora dir %q", prompt, dir)
	}
	// the scene's own list replaces the project's
	scene.LoRAs = []config.LoRA{{File: "models/loras/c.safetensors"}}
	fr2 := runner.NewFakeRunner()
	if _, err := RunVariant(context.Background(), fr2, scene, defaults, 0, 5, "out.png", nil, gatetest.Everything()); err != nil {
		t.Fatal(err)
	}
	for i, a := range fr2.Calls()[0].Args {
		if a == Flags.Prompt && fr2.Calls()[0].Args[i+1] != "a cat <lora:c:1>" {
			t.Errorf("the scene's LoRAs replace the project's: %q", fr2.Calls()[0].Args[i+1])
		}
	}
}

func TestRunVariant_LoRAsInTwoFoldersAreRefused(t *testing.T) {
	scene := config.Scene{ID: "s1", Prompt: "a cat"}
	defaults := config.Defaults{Model: "model.safetensors", Resolution: "512x512", Sampler: "euler", Steps: 20,
		LoRAs: []config.LoRA{{File: "models/loras/a.safetensors"}, {File: "models/other/b.safetensors"}}}
	fr := runner.NewFakeRunner()
	if _, err := RunVariant(context.Background(), fr, scene, defaults, 0, 5, "out.png", nil, gatetest.Everything()); err == nil || !strings.Contains(err.Error(), "different folders") {
		t.Fatalf("err = %v", err)
	}
	if len(fr.Calls()) != 0 {
		t.Error("sd must not run")
	}
}

func TestRunVariant_AnIdeogramEditRunsItsOwnBinaryWithEveryReferenceInOrder(t *testing.T) {
	fr := runner.NewFakeRunner()
	scene := config.Scene{ID: "s1", Prompt: "the girl of the first image and the man of the second on a stage", InitImage: "marina.png", RetouchRefs: []string{"ana.png", "luis.png"}}
	defaults := config.Defaults{Resolution: "1024x576", Sampler: "euler", Steps: 12,
		ModelSet: &config.ModelSet{Ideogram: true, Edit: true, DiffusionModel: "models/ideogram.gguf", LLM: "models/qwen3vl.gguf", VAE: "models/flux2-vae.safetensors"}}
	if _, err := RunVariant(context.Background(), fr, scene, defaults, 0, 5, "out.png", nil, gatetest.Everything()); err != nil {
		t.Fatal(err)
	}
	call := fr.Calls()[0]
	if call.Name != IdeogramBinary {
		t.Errorf("binary %q, want %q", call.Name, IdeogramBinary)
	}
	args := strings.Join(call.Args, " ")
	for _, want := range []string{
		"--diffusion-model models/ideogram.gguf", "--llm models/qwen3vl.gguf", "--vae models/flux2-vae.safetensors", "--diffusion-fa", "--cfg-scale 1", "--steps 12",
		"-r " + cache.InitImagePath("s1") + " -r " + cache.RefImagePath("s1", 0) + " -r " + cache.RefImagePath("s1", 1),
	} {
		if !strings.Contains(args, want) {
			t.Errorf("no %q in %s", want, args)
		}
	}
	if !strings.Contains(args, "-p <|im_start|>user\nthe girl of the first image and the man of the second on a stage<|im_end|>\n") {
		t.Errorf("the instruction goes in the chat turn the edit reads: %s", args)
	}
	for _, not := range []string{"--llm_vision", "--clip_l", "--t5xxl", "--mmap", "--offload-to-cpu"} {
		if strings.Contains(args, not) {
			t.Errorf("%s does not belong to the Ideogram family: %s", not, args)
		}
	}
}

func TestRunVariant_OtherModelsKeepTheStableBinary(t *testing.T) {
	fr := runner.NewFakeRunner()
	scene := config.Scene{ID: "s1", Prompt: "a cat"}
	defaults := config.Defaults{Model: "model.safetensors", Resolution: "512x512", Sampler: "euler", Steps: 20}
	if _, err := RunVariant(context.Background(), fr, scene, defaults, 0, 5, "out.png", nil, gatetest.Everything()); err != nil {
		t.Fatal(err)
	}
	if got := fr.Calls()[0].Name; got != Binary {
		t.Errorf("binary %q, want %q", got, Binary)
	}
}

func TestIdeogramEditPrompt_WrapsOnceAndLeavesAWrappedPromptAlone(t *testing.T) {
	plain := "put her on a roof"
	wrapped := IdeogramEditPrompt(plain)
	if wrapped != "<|im_start|>user\nput her on a roof<|im_end|>\n" {
		t.Errorf("wrapped = %q", wrapped)
	}
	if IdeogramEditPrompt(wrapped) != wrapped {
		t.Error("a prompt already in its chat turn must not be wrapped again")
	}
}

func TestRunVariant_OnlyAnIdeogramEditWrapsThePrompt(t *testing.T) {
	for name, set := range map[string]*config.ModelSet{
		"ideogram drawing": {Ideogram: true, DiffusionModel: "i.gguf", LLM: "q.gguf", VAE: "v.safetensors"},
		"kontext edit":     {Edit: true, DiffusionModel: "k.gguf", ClipL: "c", T5XXL: "t", VAE: "v.safetensors"},
	} {
		fr := runner.NewFakeRunner()
		scene := config.Scene{ID: "s1", Prompt: "a cat"}
		defaults := config.Defaults{Resolution: "512x512", Sampler: "euler", Steps: 12, ModelSet: set}
		if _, err := RunVariant(context.Background(), fr, scene, defaults, 0, 5, "out.png", nil, gatetest.Everything()); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.Join(fr.Calls()[0].Args, " "), "<|im_start|>") {
			t.Errorf("%s: the prompt of a drawing, or of another family, goes as it is", name)
		}
	}
}
