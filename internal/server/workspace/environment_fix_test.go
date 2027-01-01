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
	// GSAP and the libraries of the blocks are installed by the page now ("Motion graphics (Chrome)"): a Windows or Mac user is sent there, not to a script
	for _, goos := range []string{"windows", "darwin"} {
		for _, n := range []string{"gsap", "hyperframes-libs"} {
			if got := fixFor(n, "bash scripts/get-"+n+".sh", goos); !strings.Contains(got, "veritmo setup") || strings.Contains(got, "Git Bash") {
				t.Errorf("%s on %s: %q", n, goos, got)
			}
		}
	}
}
