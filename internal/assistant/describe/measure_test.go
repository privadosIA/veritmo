package describe

// measure_test.go: the measure of openspec change shot-prompt-from-video (task 1.2). It runs on this machine's real tools, so it is skipped unless
// VERITMO_MEASURE_VIDEOS is set (a comma-separated list of videos); VERITMO_MEASURE_MODELS lists the vision models (default: every one installed) and
// VERITMO_MEASURE_OUT is the folder it writes to (one file per video and model, with the notes the writer would be given and the time of each step).
//
//	VERITMO_MEASURE_VIDEOS=a.mp4,b.mp4 VERITMO_MEASURE_OUT=/tmp/m go test ./internal/assistant/describe -run TestMeasureVideoNotes -v -timeout 2h

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/music/transcribe"
	"veritmo/internal/platform/runner"
)

func TestMeasureVideoNotes(t *testing.T) {
	videos := os.Getenv("VERITMO_MEASURE_VIDEOS")
	if videos == "" {
		t.Skip("VERITMO_MEASURE_VIDEOS is not set")
	}
	out := os.Getenv("VERITMO_MEASURE_OUT")
	if out == "" {
		out = t.TempDir()
	}
	ctx := context.Background()
	d := FromEnv()
	models := strings.Split(os.Getenv("VERITMO_MEASURE_MODELS"), ",")
	if os.Getenv("VERITMO_MEASURE_MODELS") == "-" { // no model: only the cuts and what is heard
		models = nil
	} else if os.Getenv("VERITMO_MEASURE_MODELS") == "" {
		_, _, installed, err := d.ListModels(ctx)
		if err != nil {
			t.Fatal(err)
		}
		models = nil
		for _, m := range installed {
			models = append(models, m.Name)
		}
	}
	// The project's own whisper-cli first (the system's may be built against a library that was later updated), then the PATH.
	whisperBin, _ := filepath.Abs("../../../bin/whisper-cli")
	if _, err := os.Stat(whisperBin); err != nil {
		whisperBin, _ = exec.LookPath("whisper-cli")
	}
	whisperModel := os.Getenv("VERITMO_MEASURE_WHISPER")
	if whisperModel == "" {
		whisperModel = "../../../models/whisper/ggml-large-v3-turbo-q5_0.bin"
	}
	for _, video := range strings.Split(videos, ",") {
		name := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
		dir := filepath.Join(out, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}

		var start time.Time

		// What is heard: the same for every model.
		var lines []assist.HeardLine
		var language string
		var hearTime time.Duration
		if whisperBin != "" {
			wav := filepath.Join(t.TempDir(), "a.wav")
			if b, err := exec.Command("ffmpeg", "-y", "-v", "error", "-i", video, "-vn", "-ac", "1", "-ar", "16000", wav).CombinedOutput(); err != nil {
				t.Logf("%s has no audio to read: %s", video, b)
			} else {
				start = time.Now()
				tool := transcribe.Tool{Runner: runner.NewExecRunner(), Binary: whisperBin, Model: whisperModel, KeepRepeats: true}
				heard, err := tool.RunWords(ctx, wav, "")
				if err != nil {
					t.Fatalf("whisper: %v", err)
				}
				hearTime, language = time.Since(start), heard.Language
				var ws []assist.HeardWord
				for _, w := range heard.Words {
					ws = append(ws, assist.HeardWord{Text: w.Text, Start: w.Start, End: w.End})
				}
				lines = assist.LinesFromWords(ws, 0)
			}
		}

		start = time.Now()
		plan, err := d.VideoBlocks(ctx, video, lines)
		if err != nil {
			t.Fatalf("%s: %v", video, err)
		}
		cutTime := time.Since(start)

		summary := &strings.Builder{}
		fmt.Fprintf(summary, "# %s\n\nDuration %.1f s, %d blocks (cut and frames: %.1f s). Whisper: %.1f s, %d lines, language %q.\n\n", name, plan.Duration, len(plan.Blocks), cutTime.Seconds(), hearTime.Seconds(), len(lines), language)
		for i, b := range plan.Blocks {
			fmt.Fprintf(summary, "- block %d: %.2f–%.2f s\n", i+1, b.Start, b.End)
		}
		fmt.Fprintf(summary, "\nHeard (the same for every model):\n\n")
		for _, l := range lines {
			fmt.Fprintf(summary, "- %05.2f–%05.2f s: %s\n", l.Start, l.End, l.Text)
		}
		fmt.Fprintf(summary, "\n| model | see (s) | calls | result |\n|---|---|---|---|\n")
		for _, m := range models {
			start = time.Now()
			seen, err := d.SeeVideo(ctx, plan, Options{Model: m})
			took := time.Since(start)
			file := filepath.Join(dir, strings.NewReplacer("/", "_", ":", "_").Replace(m)+".md")
			if err != nil {
				fmt.Fprintf(summary, "| %s | %.0f | - | %v |\n", m, took.Seconds(), err)
				os.WriteFile(file, []byte(fmt.Sprintf("# %s\n\nFailed after %.0f s: %v\n", m, took.Seconds(), err)), 0o644)
				continue
			}
			notes := assist.ShotNotes{Duration: plan.Duration, Language: language, Blocks: seen.Blocks, Look: seen.Look, Lines: lines}
			fmt.Fprintf(summary, "| %s | %.0f | %d | ok |\n", m, took.Seconds(), seen.Calls)
			body := fmt.Sprintf("# %s on %s\n\nSeeing the video took %.0f s (%d calls, model loading included).\n\n```\n%s```\n\nWarnings the person would read:\n", m, name, took.Seconds(), seen.Calls, notes.Text())
			for _, w := range notes.Warnings() {
				body += "- " + w + "\n"
			}
			os.WriteFile(file, []byte(body), 0o644)
		}
		os.WriteFile(filepath.Join(dir, "summary.md"), []byte(summary.String()), 0o644)
		t.Logf("written to %s", dir)
	}
}
