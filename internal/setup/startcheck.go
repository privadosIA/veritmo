package setup

// startcheck.go: after an install the programs it put on the disk are run once (their version), and the ones that do not start are said, with the library of the
// system each one lacks and the package that brings it: a Blender without libSM.so.6 unpacks without a word and only fails when it is used, and "done" would be a lie.

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	"veritmo/internal/platform/syslibs"
)

// StartProblem is a program of the install that is on the disk and does not start.
type StartProblem struct {
	// Program is the id of the component (blender, chrome, ffmpeg) and Path the file that was run.
	Program string `json:"program"`
	Path    string `json:"path"`
	// Problem, Libs, Packages and Command are what the system said and what to install (see syslibs.Report).
	Problem  string   `json:"problem"`
	Libs     []string `json:"libs,omitempty"`
	Packages []string `json:"packages,omitempty"`
	Command  string   `json:"command,omitempty"`
}

// probeProgram runs a program and says why it does not start, or nil (a variable so that a test does not need a real one).
var probeProgram = func(ctx context.Context, path string) *syslibs.Report { return syslibs.Check(ctx, path, "--version") }

// programsOf are the programs a component puts on the disk, under the install folder: each one a list of the files it can be (the same program on each system:
// the .exe of Windows, the app of a Mac). The names are the real ones of the executables, which are not always the id of the component (acestep installs
// ace-lm, ace-synth and ace-server; kimodo, kmd-generate). A component with no program of its own to run (the libraries, the services that run with a runtime of
// their own) has none: noProgram says which.
func programsOf(dir, id string) [][]string {
	bin := filepath.Join(dir, "bin")
	exe := func(base string) []string { return []string{base, base + ".exe"} }
	in := func(names ...string) [][]string {
		var out [][]string
		for _, n := range names {
			out = append(out, exe(filepath.Join(bin, n)))
		}
		return out
	}
	switch id {
	case "blender":
		return [][]string{{filepath.Join(bin, "blender", "blender"), filepath.Join(bin, "blender", "blender.exe"),
			filepath.Join(bin, "blender", "Blender.app", "Contents", "MacOS", "Blender")}}
	case "chrome":
		return [][]string{{filepath.Join(bin, "chrome-for-testing", "chrome-linux64", "chrome"), filepath.Join(bin, "chrome-for-testing", "chrome-win64", "chrome.exe"),
			filepath.Join(bin, "chrome-for-testing", "chrome-mac-arm64", "Google Chrome for Testing.app", "Contents", "MacOS", "Google Chrome for Testing")}}
	case "realesrgan":
		return [][]string{exe(filepath.Join(bin, "realesrgan", "realesrgan-ncnn-vulkan"))}
	case "rife":
		return [][]string{exe(filepath.Join(bin, "rife", "rife-ncnn-vulkan"))}
	case "acestep":
		return in("ace-lm", "ace-synth", "ace-server")
	case "audiocpp":
		return in("audiocpp_cli", "audiocpp_server")
	case "kimodo":
		return in("kmd-generate", "kmd-encode")
	case "piper", "sd", "whisper-cli", "demucs", "yt-dlp", "ffmpeg", "ffprobe":
		return in(id)
	}
	return nil
}

// noProgram says whether a component has nothing to run on its own: the libraries (libtorch, GSAP, the HyperFrames ones) and the services, which are started by
// the server with their runtime.
func noProgram(id string) bool {
	return services[id] || id == "libtorch" || id == "gsap" || id == "hyperframes-libs"
}

// CheckPrograms runs every program of the plan that is on the disk and returns the ones that do not start. Only what is built for this system is run (an install
// made for a container, or one that is built by hand, has nothing here to run); a file that is not there is not a problem of this check.
func CheckPrograms(ctx context.Context, p Plan) []StartProblem {
	if p.Mode == ModeDocker || p.Build || p.Dir == "" {
		return nil
	}
	var out []StartProblem
	seen := map[string]bool{}
	for _, it := range p.Items {
		if (it.Kind != "archive" && it.Kind != "file") || seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		for _, candidates := range programsOf(p.Dir, it.ID) {
			for _, f := range candidates {
				if fi, err := os.Stat(f); err != nil || fi.IsDir() || fi.Mode()&0o111 == 0 && runtime.GOOS != "windows" {
					continue
				}
				if r := probeProgram(ctx, f); r != nil {
					out = append(out, StartProblem{Program: filepath.Base(f), Path: f, Problem: r.Problem, Libs: r.Libs, Packages: r.Packages, Command: r.Command})
				}
				break
			}
		}
	}
	return out
}
