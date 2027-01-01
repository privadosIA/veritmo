package workspace

import (
	"runtime"

	"veritmo/internal/setup"
)

// setupFix is how a Windows or Mac user adds what the installer manages: the scripts of the repository are for Linux.
const setupFix = "run `veritmo setup` and choose Manage → Add features"

// setupManaged are the programs `veritmo setup` downloads on every system.
var setupManaged = map[string]bool{
	"piper": true, "sd": true, "ffmpeg": true, "ffprobe": true, "ace-lm": true, "ace-synth": true, "ace-server": true,
	"audiocpp_cli": true, "yt-dlp": true, "whisper-cli": true, "demucs": true, "kmd-generate": true,
	// GSAP and the libraries of the HyperFrames blocks come with "Motion graphics (Chrome)", like the browser and Blender with their own features
	"gsap": true, "hyperframes-libs": true,
}

// fixFor is how a missing binary is fixed on an operating system (runtime.GOOS): linux is what the spec says (a script or a package manager),
// and the others say what works there instead.
func fixFor(name, linux, goos string) string {
	if goos == "linux" {
		return linux
	}
	if setupManaged[name] {
		if _, ok := setup.InstalledFrom(name, goos, archOf(goos)); ok {
			return setupFix
		}
		return "there is no build of it for this system yet (optional)" // the page has none for it: sending the person there would end in nothing
	}
	switch name {
	case "nvidia-smi":
		if goos == "darwin" {
			return "a Mac has no NVIDIA GPU: it is not needed (optional)"
		}
		return "install the NVIDIA driver, which includes it (optional: only the --gpu VRAM check uses it)"
	}
	return linux
}

// fixGOOS is the system the hints are for (a variable so that the tests of the report, which name the Linux scripts, do not depend on where they run).
var fixGOOS = runtime.GOOS

func currentFix(name, linux string) string { return fixFor(name, linux, fixGOOS) }

// archOf is the architecture the page installs for on a system (runtime.GOARCH of the machines it supports): a Mac is Apple Silicon.
func archOf(goos string) string {
	if goos == "darwin" {
		return "arm64"
	}
	return "amd64"
}
