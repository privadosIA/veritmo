package workspace

import (
	"strings"
	"testing"
)

func init() { fixGOOS = "linux" }

func TestFixForIsOfTheSystem(t *testing.T) {
	if got := fixFor("ace-lm", "bash scripts/build-acestep.sh", "linux"); got != "bash scripts/build-acestep.sh" {
		t.Fatal(got)
	}
	for _, goos := range []string{"windows", "darwin"} {
		for _, n := range []string{"ffmpeg", "ffprobe", "ace-lm", "ace-synth", "ace-server", "yt-dlp"} {
			if got := fixFor(n, "bash scripts/x.sh", goos); !strings.Contains(got, "veritmo setup") {
				t.Errorf("%s on %s: %q", n, goos, got)
			}
		}
	}
	if got := fixFor("nvidia-smi", "x", "darwin"); strings.Contains(got, "driver") {
		t.Error(got)
	}
	if got := fixFor("gsap", "bash scripts/get-gsap.sh", "windows"); !strings.Contains(got, "Git Bash") {
		t.Error(got)
	}
}
