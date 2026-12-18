package workspace

import "runtime"

// setupFix is how a Windows or Mac user adds what the installer manages: the scripts of the repository are for Linux.
const setupFix = "run `veritmo setup` and choose Manage → Add features"

// setupManaged are the programs `veritmo setup` downloads on every system.
var setupManaged = map[string]bool{
	"piper": true, "sd": true, "ffmpeg": true, "ffprobe": true, "ace-lm": true, "ace-synth": true, "ace-server": true,
	"audiocpp_cli": true, "yt-dlp": true, "whisper-cli": true, "demucs": true,
}

// fixFor is how a missing binary is fixed on an operating system (runtime.GOOS): linux is what the spec says (a script or a package manager),
// and the others say what works there instead.
func fixFor(name, linux, goos string) string {
	if goos == "linux" {
		return linux
	}
	if setupManaged[name] {
		return setupFix
	}
	switch name {
	case "nvidia-smi":
		if goos == "darwin" {
			return "a Mac has no NVIDIA GPU: it is not needed (optional)"
		}
		return "install the NVIDIA driver, which includes it (optional: only the --gpu VRAM check uses it)"
	case "gsap", "hyperframes-libs":
		if goos == "windows" {
			return linux + " in Git Bash"
		}
	}
	return linux
}

// fixGOOS is the system the hints are for (a variable so that the tests of the report, which name the Linux scripts, do not depend on where they run).
var fixGOOS = runtime.GOOS

func currentFix(name, linux string) string { return fixFor(name, linux, fixGOOS) }
