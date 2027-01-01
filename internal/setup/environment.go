package setup

// environment.go: how the programs the Environment report lists are installed from the page `veritmo setup` opens (and `veritmo serve` serves at /setup/): which
// component of the manifest each one is, and which features of the capability table bring it. The report says it next to every missing program so that nobody
// has to guess which box to tick ("3D scenes (Blender)"), and a test keeps the report and the page from drifting apart.

import (
	"slices"
	"sync"

	"veritmo/internal/capability"
	"veritmo/internal/components"
	"veritmo/internal/platform/machine"
)

// environmentComponents is the component of the manifest behind each name of the Environment report that the installer page installs. The names that are
// not here are not installed by the page: nvidia-smi comes with the NVIDIA driver, and sd-ideogram is built on the machine (localBuilds).
var environmentComponents = map[string]string{
	"piper": "piper", "sd": "sd", "ffmpeg": "ffmpeg", "ffprobe": "ffprobe",
	"ace-lm": "acestep", "ace-synth": "acestep", "ace-server": "acestep", "audiocpp_cli": "audiocpp",
	"yt-dlp": "yt-dlp", "whisper-cli": "whisper-cli", "demucs": "demucs", "kmd-generate": "kimodo",
	"chrome": "chrome", "blender": "blender", "gsap": "gsap", "hyperframes-libs": "hyperframes-libs",
}

// sameArchive are the programs that have no entry of their own on some system because the archive of another one carries them.
var sameArchive = map[string]string{"ffprobe": "ffmpeg"}

// EnvironmentFeature is a feature of the installer page, as the person reads it there.
type EnvironmentFeature struct {
	ID    string          `json:"id"`
	Title capability.Text `json:"title"`
}

// EnvironmentRef says how the installer page brings a program of the Environment report.
type EnvironmentRef struct {
	// Features are the ones that bring it: ticking any of them installs it (the page's own ids and titles).
	Features []EnvironmentFeature `json:"features,omitempty"`
	// Base says it comes with every install, whatever is ticked (ffmpeg, where the system has a build of it for the page to download).
	Base bool `json:"base,omitempty"`
	// Manifest says which manifest the answer comes from: "release" is the one the page installs from (the one the archive carries, or the release that
	// components.lock names), so the answer is what the page will do; "program" is the components.json the program was built with, because no other is at
	// hand (a program without its archive, before the page has opened): the release may differ, and the page is the one that says.
	Manifest string `json:"manifest"`
}

// Manifests Environment may read.
const (
	ManifestRelease = "release"
	ManifestProgram = "program"
)

var (
	envMu      sync.Mutex
	envLocal   func() (components.Manifest, error) // reads the manifest the page installs from when it is a file (set by UseLocalManifest)
	envRelease *components.Manifest                // the manifest the page installs from: the file envLocal read, or the one the page downloaded
	envProgram components.Manifest
	envProgOK  bool
	envTable   capability.Table
)

// UseLocalManifest tells Environment where the manifest the page installs from is when it is a file (the components.json of the release archive, or the one
// given with --manifest), so that both answer from the same one. A page that downloads its manifest (components.lock and no archive) calls RememberManifest
// once it has it. Calling it again replaces the source and forgets what was read.
func UseLocalManifest(load func() (components.Manifest, error)) {
	envMu.Lock()
	defer envMu.Unlock()
	envLocal, envRelease = load, nil
}

// RememberManifest records the manifest the page installs from, once it has it (it is downloaded, and Environment never goes to the network).
func RememberManifest(m components.Manifest) {
	envMu.Lock()
	defer envMu.Unlock()
	envRelease = &m
}

// environmentManifest is the manifest Environment answers from, and which one it is.
func environmentManifest() (components.Manifest, string) {
	envMu.Lock()
	defer envMu.Unlock()
	if envRelease == nil && envLocal != nil {
		if m, err := envLocal(); err == nil {
			envRelease = &m
		}
	}
	if envRelease != nil {
		return *envRelease, ManifestRelease
	}
	if !envProgOK {
		envProgram, _ = components.LoadSource()
		envProgOK = true
	}
	return envProgram, ManifestProgram
}

// InstalledFrom says how the installer page brings the program the Environment report calls name on this system (runtime.GOOS and runtime.GOARCH), or false
// when it does not: the page has no component of it, or none for this system (ffmpeg on Linux is the package manager's).
func InstalledFrom(name, goos, goarch string) (EnvironmentRef, bool) {
	if _, ok := environmentComponents[name]; !ok {
		return EnvironmentRef{}, false
	}
	m, from := environmentManifest()
	envMu.Lock()
	if envTable == nil {
		envTable, _ = capability.Load()
	}
	t := envTable
	envMu.Unlock()
	ref, ok := installedFrom(m, t, name, goos, goarch)
	ref.Manifest = from
	return ref, ok
}

// installedFrom is InstalledFrom against a given manifest and table.
func installedFrom(man components.Manifest, table capability.Table, name, goos, goarch string) (EnvironmentRef, bool) {
	id, ok := environmentComponents[name]
	if !ok {
		return EnvironmentRef{}, false
	}
	sys, arch := SystemArch(machine.Machine{OS: goos, Arch: goarch})
	has := func(id string) bool {
		for _, e := range man.Components {
			if e.ID == id && e.System == sys && e.Arch == arch {
				return true
			}
		}
		return false
	}
	if !has(id) {
		// the one zip of ffmpeg on Windows holds ffprobe too: it has no entry of its own, and it is installed with ffmpeg
		if id = sameArchive[id]; id == "" || !has(id) {
			return EnvironmentRef{}, false
		}
	}
	ref := EnvironmentRef{Base: slices.Contains(baseComponents, id)}
	for _, r := range table {
		if slices.Contains(featureComponents[r.ID], id) {
			ref.Features = append(ref.Features, EnvironmentFeature{ID: r.ID, Title: r.Title})
		}
	}
	return ref, ref.Base || len(ref.Features) > 0
}
