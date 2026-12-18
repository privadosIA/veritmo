package pipeline

import (
	"context"
	"os"
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

func dialogueFixture(t *testing.T, lines []config.SceneLine, svc *fakeLipsync) *lipsyncFixture {
	t.Helper()
	f := newLipsyncFixture(t, false, svc) // no demucs: a dialogue scene needs no stem of a song
	f.cfg.Scenes[0] = config.Scene{ID: "s1", Lipsync: true, Lines: lines}
	if err := os.WriteFile("cache/scene_s1.wav", []byte("dialogue"), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestLipsyncDialogue_OneSpeakerIsSyncedToTheScenesOwnAudio(t *testing.T) {
	svc := &fakeLipsync{ready: true}
	f := dialogueFixture(t, []config.SceneLine{{Voice: "a.onnx", Who: "Luna", Text: "hi"}, {Voice: "a.onnx", Who: "Luna", Text: "again"}}, svc)
	got := f.apply(t)
	if !strings.HasPrefix(got, "cache/scene_s1.lipsync.") {
		t.Fatalf("the re-synced clip is the one the join uses: %q", got)
	}
	var slice string
	for _, c := range f.run.Calls() {
		if line := strings.Join(c.Args, " "); c.Name == "ffmpeg" && strings.Contains(line, "-ar 16000") {
			slice = line
		}
	}
	if !strings.Contains(slice, "-ss 0.000 -t 3.000 -i cache/scene_s1.wav") {
		t.Errorf("the voice is the scene's own audio, from its start: %q", slice)
	}
	if f.calls("demucs") != 0 {
		t.Error("a dialogue has no stem to separate")
	}
	// the same clip and the same dialogue are not sent again
	if again := f.apply(t); again != got || len(svc.jobs) != 1 {
		t.Errorf("cached: %q, %d jobs", again, len(svc.jobs))
	}
}

func TestLipsyncDialogue_TwoSpeakersKeepTheClipAndSayWhy(t *testing.T) {
	svc := &fakeLipsync{ready: true}
	f := dialogueFixture(t, []config.SceneLine{{Voice: "a.onnx", Who: "Luna", Text: "hi"}, {Voice: "b.onnx", Who: "Teo", Text: "hello"}}, svc)
	if got := f.apply(t); got != "cache/scene_s1.mp4" {
		t.Errorf("the scene keeps its clip: %q", got)
	}
	if len(svc.jobs) != 0 {
		t.Error("the service was asked about faces it cannot tell apart")
	}
	if !strings.Contains(f.buf.String(), "2 speakers and the service cannot tell their faces apart") {
		t.Errorf("the run says why: %s", f.buf.String())
	}
}

func TestLipsyncDialogue_ServiceNotReady(t *testing.T) {
	svc := &fakeLipsync{ready: false, why: "the service is stopped"}
	f := dialogueFixture(t, []config.SceneLine{{Voice: "a.onnx", Who: "Luna", Text: "hi"}}, svc)
	if got := f.step.apply(context.Background(), 0, f.cfg.Scenes[0], "cache/scene_s1.mp4", 3); got != "cache/scene_s1.mp4" || !strings.Contains(f.buf.String(), "the service is stopped") {
		t.Errorf("%q %s", got, f.buf.String())
	}
}
