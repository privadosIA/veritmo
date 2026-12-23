package kit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
)

// TestRealDrums cuts the kit of real drums parts. It is a measurement, not a check: it runs only with VERITMO_KIT_DRUMS (the WAV or MP3 files of drums
// parts, separated by commas) and writes the sounds to VERITMO_KIT_OUT/<file name>/<kind>.wav so they can be listened to.
func TestRealDrums(t *testing.T) {
	files := os.Getenv("VERITMO_KIT_DRUMS")
	out := os.Getenv("VERITMO_KIT_OUT")
	if files == "" || out == "" {
		t.Skip("a measurement: set VERITMO_KIT_DRUMS and VERITMO_KIT_OUT")
	}
	for _, f := range strings.Split(files, ",") {
		x, err := Decode(context.Background(), runner.NewExecRunner(), f, 0)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		name := filepath.Base(filepath.Dir(f)) + "-" + strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
		got := SongKit(x, name)
		cands := FromDrums(x, 64)
		count := map[Kind]int{}
		for _, c := range cands {
			count[c.Kind]++
		}
		t.Logf("%s: %.0f s, %d hits cut (kick %d, snare %d, hat %d, other %d)", name, float64(len(x))/Rate, len(cands), count[Kick], count[Snare], count[Hat], count[Other])
		for _, p := range got {
			t.Logf("  kept %-5s %4.0f ms, peak %.1f dB", p.Sound.Name, p.Sound.Seconds*1000, p.Sound.Peak)
			dir := filepath.Join(out, name)
			_ = os.MkdirAll(dir, 0o755)
			if err := os.WriteFile(filepath.Join(dir, p.Sound.Name+".wav"), EncodeWAV(p.Samples), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
