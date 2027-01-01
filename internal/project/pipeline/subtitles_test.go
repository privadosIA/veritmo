package pipeline

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/music/videoclip"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

func TestSubtitleArgsBurnTheTextAndCopyTheAudio(t *testing.T) {
	args := strings.Join(SubtitleArgs("out/a.mp4", "sources/lyrics.ass", "tmp/b.mp4"), " ")
	for _, want := range []string{"-i out/a.mp4", "-vf ass=sources/lyrics.ass", "-c:a copy", "tmp/b.mp4"} {
		if !strings.Contains(args, want) {
			t.Errorf("%q is not in %s", want, args)
		}
	}
}

func TestSubtitlesAreBurnedIntoTheFinishedVideoAndItsLengthIsUnchanged(t *testing.T) {
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " is not installed")
		}
	}
	if out, _ := exec.Command("ffmpeg", "-hide_banner", "-filters").Output(); !strings.Contains(string(out), " ass ") {
		t.Skip("this ffmpeg has no libass (the ass filter): the subtitles cannot be burned with it")
	}
	chdirTemp(t)
	for _, d := range []string{"tmp", "out", "sources"} {
		os.MkdirAll(d, 0o755)
	}
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=black:s=640x360:r=25:d=4", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo",
		"-t", "4", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "out/v.mp4").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	words := []videoclip.Word{{Text: "hello", Start: 0.5, End: 1.0}, {Text: "world", Start: 1.5, End: 2.0}}
	ass := videoclip.ASS([]videoclip.LyricsPiece{{Mode: videoclip.LyricsKaraoke, Start: 0, End: 4, Words: words}}, videoclip.LyricsStyle{Width: 640, Height: 360, Lit: "#ff0000", Unlit: "#00ff00"})
	if err := os.WriteFile("sources/lyrics.ass", []byte(ass), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Project: "l", Output: config.Output{Mode: config.ModeVideo, File: "out/v.mp4"}, Subtitles: &config.Subtitles{File: "lyrics.ass"}}
	r := runner.NewExecRunner()
	var buf bytes.Buffer
	if err := burnSubtitles(context.Background(), cfg, events.New(&buf, true), assembleRunnerAdapter{r: r}, "", "tmp"); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	dur := func() float64 {
		out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", "out/v.mp4").Output()
		if err != nil {
			t.Fatal(err)
		}
		d, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
		return d
	}
	if d := dur(); d < 3.98 || d > 4.05 {
		t.Errorf("the video lasts %.3f s after the text, it lasted 4", d)
	}
	// the picture at 1.0 s has the first word lit (red), the one at 0.2 s has no text at all
	frame := func(at string) []byte {
		out, err := exec.Command("ffmpeg", "-v", "error", "-ss", at, "-i", "out/v.mp4", "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	reds := func(raw []byte) (n int) {
		for i := 0; i+2 < len(raw); i += 3 {
			if raw[i] > 200 && raw[i+1] < 60 && raw[i+2] < 60 {
				n++
			}
		}
		return
	}
	if reds(frame("0.2")) != 0 || reds(frame("1.0")) == 0 {
		t.Error("the text is not in the video where its words are sung")
	}
	// without subtitles the stage does nothing
	cfg.Subtitles = nil
	if err := burnSubtitles(context.Background(), cfg, events.New(&buf, true), assembleRunnerAdapter{r: r}, "", "tmp"); err != nil {
		t.Error(err)
	}
}
