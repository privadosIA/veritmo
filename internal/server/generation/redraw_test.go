package generation

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/agegate/gatetest"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/server/workspace"
)

// A picture is redrawn with one run of sd on the card with the most free memory, with the seed and the instruction given and the reference as the
// picture to edit; what sd writes is what comes back.
func TestRedrawWithRunsSdOnceOnTheFreestCardWithTheSeedAndTheInstruction(t *testing.T) {
	ref := filepath.Join(t.TempDir(), "reference.png") // fitted by the caller into cache/scene_<id>.init.png
	if err := os.WriteFile(ref, pngBytes(4, 6), 0o644); err != nil {
		t.Fatal(err)
	}
	var calls []runner.Invocation
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		calls = append(calls, inv)
		for i, a := range inv.Args {
			if (a == "-o" || a == "--output") && i+1 < len(inv.Args) {
				if err := os.WriteFile(inv.Args[i+1], []byte("the-picture"), 0o644); err != nil {
					return runner.ScriptedResult{Err: err}
				}
			}
		}
		return runner.ScriptedResult{}
	})
	retouch := &config.Retouch{Resolution: "512x512", ModelSet: config.ModelSet{DiffusionModel: "models/k.gguf", VAE: "models/ae.safetensors", ClipL: "models/c.safetensors", T5XXL: "models/t.safetensors"}}
	cfg := &config.Config{Defaults: config.Defaults{Sampler: "euler", FPS: 30, Resolution: "512x512", Steps: 20, Retouch: retouch}}
	view, scene := cfg.RetouchView(config.Scene{ID: "costume", Speed: 1, Prompt: "Redraw her in a yellow raincoat", Retouch: ref})
	gpus := []workspace.GPUStatus{{Index: 0, FreeVRAMMB: 4000}, {Index: 1, FreeVRAMMB: 11000}}
	got, err := redrawWith(context.Background(), fr, gpus, scene, view.Defaults, 77, gatetest.Everything())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "the-picture" || len(calls) != 1 {
		t.Fatalf("%q after %d runs", got, len(calls))
	}
	args := strings.Join(calls[0].Args, " ")
	if !strings.Contains(args, "yellow raincoat") || !strings.Contains(args, "77") || !strings.Contains(args, cache.InitImagePath("costume")) {
		t.Errorf("sd must get the instruction, the seed and the reference: %s", args)
	}
	if !strings.Contains(strings.Join(calls[0].Env, " "), "CUDA_VISIBLE_DEVICES=1") {
		t.Errorf("the card with the most free memory: %v", calls[0].Env)
	}
}

// The whole path: the reference picture is fitted to where sd reads it (ffmpeg), sd is run once and the fitted file is taken away after.
func TestRedrawPictureFitsTheReferenceThenRunsSd(t *testing.T) {
	s := genServer(t, fullCatalog())
	var names []string
	var initSeen string
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		names = append(names, inv.Name)
		switch {
		case inv.Name == "ffmpeg":
			init := inv.Args[len(inv.Args)-1]
			initSeen = init
			if err := os.WriteFile(init, []byte("fitted"), 0o644); err != nil {
				return runner.ScriptedResult{Err: err}
			}
		default:
			for i, a := range inv.Args {
				if a == "-o" {
					if _, err := os.Stat(initSeen); err != nil {
						return runner.ScriptedResult{Err: err}
					}
					_ = os.WriteFile(inv.Args[i+1], []byte("redrawn"), 0o644)
				}
			}
		}
		return runner.ScriptedResult{}
	})
	s.MediaRunner = fr
	got, err := s.RedrawPicture(context.Background(), pngBytes(8, 12), "Redraw her in a raincoat", 5, "")
	if err != nil || string(got) != "redrawn" {
		t.Fatalf("%q %v", got, err)
	}
	if len(names) != 2 || names[0] != "ffmpeg" {
		t.Errorf("one fit and one drawing: %v", names)
	}
	if _, err := os.Stat(initSeen); !os.IsNotExist(err) {
		t.Errorf("the fitted picture is taken away: %v", err)
	}
}
