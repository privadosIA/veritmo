package assemble

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// framesOf is the number of video frames of a file and its rate, as ffprobe counts them.
func framesOf(t *testing.T, path string) (int, string) {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-count_frames", "-select_streams", "v:0", "-show_entries", "stream=nb_read_frames,r_frame_rate", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Split(strings.TrimSpace(string(out)), ",")
	n, _ := strconv.Atoi(f[1])
	return n, f[0]
}

// A clip the engine made longer than the piece (5 s for a shot of 4.3 s, an engine's grid does not hit the piece's frames) is trimmed: the scene has
// exactly the frames of its piece, at the video's rate, and plays at the clip's own speed.
func TestAnimatedClipLongerThanTheShotIsTrimmedToItsFrames(t *testing.T) {
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " is not installed")
		}
	}
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mp4")
	// a 5.04 s clip at 24 fps whose picture counts the seconds, with a silent track
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=s=160x90:r=24:d=5.04", "-pix_fmt", "yuv420p", clip).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, tc := range []struct {
		name   string
		secs   float64
		frames int
	}{{"4.32 s (108 frames at 25 fps)", 4.32, 108}, {"4.3 s", 4.3, 108}, {"exactly the clip", 5.04, 126}} {
		scene := Scene{ID: "p001", AnimatedPath: clip, AnimatedDuration: 5.04, Duration: tc.secs, Silent: true, Width: 160, Height: 90}
		out := filepath.Join(dir, "out.mp4")
		if b, err := exec.Command("ffmpeg", append([]string{"-v", "error"}, BuildClipArgs(scene, 25, out)...)...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", tc.name, err, b)
		}
		n, rate := framesOf(t, out)
		want := tc.frames
		if tc.name == "4.3 s" {
			want = 108 // 4.3 s is 107.5 frames: the encoder rounds up to the whole frame
			if n < 107 || n > 108 {
				t.Errorf("%s: %d frames", tc.name, n)
			}
			continue
		}
		if n != want || rate != "25/1" {
			t.Errorf("%s: %d frames at %s, want %d at 25/1", tc.name, n, rate, want)
		}
		// no slow-down: the same clip played at its own speed would show the 4.32 s counter, a stretched one would end earlier
		if scene.Duration < scene.AnimatedDuration && animatedFactor(scene) != 1 {
			t.Errorf("%s: the clip is stretched by %v", tc.name, animatedFactor(scene))
		}
	}
}
