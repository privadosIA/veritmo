package pipeline

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

// A project with an own_video ends with the sound of that video, as it is, under the picture it made: the audio packets of the result are the source's.
func TestAProjectWithAnOwnVideoKeepsItsOriginalSound(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, config.SourcesSubdir), 0o755); err != nil {
		t.Fatal(err)
	}
	ff := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	source := filepath.Join(dir, config.SourcesSubdir, "mi-video.mp4")
	ff("-f", "lavfi", "-i", "testsrc=d=2:s=64x64:r=25", "-f", "lavfi", "-i", "sine=d=2:r=48000", "-c:v", "libx264", "-c:a", "aac", "-shortest", source)
	joined := filepath.Join(dir, "joined.mp4") // the picture the pieces made: longer than the sound, so nothing is cut
	ff("-f", "lavfi", "-i", "testsrc=d=3:s=64x64:r=25", "-c:v", "libx264", joined)
	out := filepath.Join(dir, "out.mp4")

	base := runner.NewExecRunner()
	exec := dirRunner{r: base, dir: dir}
	cfg := &config.Config{OwnVideo: "mi-video.mp4", BGM: &config.BGM{File: "song.wav", SongMaster: true}}
	var log strings.Builder
	if err := keepOriginalSound(context.Background(), cfg, events.New(&log, true), exec, assembleRunnerAdapter{r: exec}, joined, out); err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	hash := func(p string) string {
		b, err := exec.Run(context.Background(), "ffmpeg", []string{"-v", "error", "-i", p, "-map", "0:a:0", "-c", "copy", "-f", "md5", "-"})
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(b))
	}
	if got, want := hash(out), hash(source); got != want {
		t.Errorf("the audio of the result is not the video's: %s, want %s", got, want)
	}
	if strings.Contains(log.String(), "encoded once") {
		t.Errorf("AAC goes into the MP4 as it is, and it was encoded: %s", log.String())
	}
}
