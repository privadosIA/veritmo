package animate

import (
	"context"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/platform/agegate/gatetest"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

type argsRunner struct{ calls [][]string }

func (r *argsRunner) Run(_ context.Context, name string, args []string, _ ...runner.Option) ([]byte, error) {
	r.calls = append(r.calls, append([]string{name}, args...))
	return nil, nil
}

func TestAClipAskedForwardIsNotReversed(t *testing.T) {
	for playback, reversed := range map[string]bool{"": true, "loop": true, "forward": false} {
		r := &argsRunner{}
		a := &config.Animate{Engine: config.EngineLTX, Resolution: "768x416", Frames: 97, Playback: playback}
		_, err := Run(context.Background(), r, Params{Cleared: gatetest.Everything(), Scene: config.Scene{ID: "s", Animate: true, MotionPrompt: "walks"},
			Defaults: config.Defaults{Animate: a}, Image: "s.png", RawPath: "tmp/anim_s.avi", OutPath: "s.anim.mp4"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		last := strings.Join(r.calls[len(r.calls)-1], " ")
		if got := strings.Contains(last, "reverse"); got != reversed {
			t.Errorf("playback %q: reversed %v: %s", playback, got, last)
		}
		if !slices.ContainsFunc(r.calls, func(c []string) bool { return strings.Contains(strings.Join(c, " "), "--video-frames 97") }) {
			t.Errorf("playback %q: the model is not asked for the 97 frames: %v", playback, r.calls)
		}
	}
}
