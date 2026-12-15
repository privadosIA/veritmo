package music

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
)

func ownVideoFixture(t *testing.T, dir, name, audio string) {
	t.Helper()
	args := []string{"-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=d=2:s=64x64:r=25"}
	if audio != "" {
		args = append(args, "-f", "lavfi", "-i", audio, "-c:a", "aac", "-shortest")
	}
	args = append(args, "-c:v", "libx264", filepath.Join(dir, name))
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func decodedHash(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-map", "0:a:0", "-c:a", "pcm_s16le", "-f", "md5", "-").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return strings.TrimSpace(string(out))
}

// The song is the video's sound: a WAV at the stream's own rate and channels whose decoded samples are the video's; a name that is taken is never overwritten;
// a video with no sound is refused.
func TestExtractOwnVideoAudioKeepsTheSamplesOfTheVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	ownVideoFixture(t, dir, "mi-video.mp4", "sine=d=2:r=48000") // 48 kHz mono sine (a stereo one is made below)
	r := runner.NewExecRunner()
	name, err := extractOwnVideoAudio(context.Background(), r, dir, "mi-video.mp4")
	if err != nil || name != "mi-video.wav" {
		t.Fatalf("extract = %q, %v", name, err)
	}
	if got, want := decodedHash(t, filepath.Join(dir, name)), decodedHash(t, filepath.Join(dir, "mi-video.mp4")); got != want {
		t.Errorf("the samples of the WAV are not the video's: %s, want %s", got, want)
	}
	out, _ := exec.Command("ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "stream=sample_rate,channels,codec_name", "-of", "csv=p=0", filepath.Join(dir, name)).Output()
	if strings.TrimSpace(string(out)) != "pcm_s16le,48000,1" {
		t.Errorf("the WAV is %q: it must keep the stream's rate and channels", out)
	}

	// the name is taken: the existing file is untouched and the audio gets another name
	before, _ := os.ReadFile(filepath.Join(dir, "mi-video.wav"))
	again, err := extractOwnVideoAudio(context.Background(), r, dir, "mi-video.mp4")
	if err != nil || again != "mi-video-2.wav" {
		t.Fatalf("second extract = %q, %v", again, err)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "mi-video.wav")); string(after) != string(before) {
		t.Error("the WAV that was there was overwritten")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".*part*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}

	// no sound
	ownVideoFixture(t, dir, "mudo.mp4", "")
	if _, err := extractOwnVideoAudio(context.Background(), r, dir, "mudo.mp4"); !errors.Is(err, ErrOwnVideoNoSound) {
		t.Errorf("a silent video: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "mudo.wav")); err == nil {
		t.Error("a silent video left a WAV")
	}
}
