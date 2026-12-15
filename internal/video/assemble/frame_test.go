package assemble

import (
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// BuildFrameArgs writes the frame asked for: a clip whose brightness grows with the frame number gives back, for frame n, the brightness of frame n.
func TestBuildFrameArgsWritesTheFrameAsked(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mp4")
	// 30 frames of a flat picture whose luma is 20+7n (limited range): neighbouring frames differ by about 8 in RGB, far above the encoder's noise
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=black:s=32x32:r=24,format=yuv420p,geq=lum='20+7*N':cb=128:cr=128",
		"-frames:v", "30", "-c:v", "libx264", "-crf", "10", "-pix_fmt", "yuv420p", clip).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, idx := range []int{0, 1, 17, 29} {
		out := filepath.Join(dir, "frame.png")
		if b, err := exec.Command("ffmpeg", append([]string{"-v", "error"}, BuildFrameArgs(clip, idx, out)...)...).CombinedOutput(); err != nil {
			t.Fatalf("frame %d: %v: %s", idx, err, b)
		}
		f, err := os.Open(out)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		r, _, _, _ := img.At(16, 16).RGBA()
		got := float64(r >> 8)
		want := (float64(20+7*idx) - 16) * 255 / 219
		if math.Abs(got-want) > 4 {
			t.Errorf("frame %d: brightness %.0f, want about %.0f (the neighbours are %.0f away)", idx, got, want, 7*255/219.0)
		}
	}
}
