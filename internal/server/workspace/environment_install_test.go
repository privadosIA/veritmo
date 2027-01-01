package workspace

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/components"
	"veritmo/internal/setup"
)

// otherWays are the things the Environment report can list as missing that the installer page (`veritmo setup`, /setup/) does not install on Linux, with what
// their `fix` has to say to a person who has only the download, which has no scripts/: each is a case of its own.
var otherWays = map[string]string{
	"nvidia-smi":  "NVIDIA driver",   // it comes with the driver of the card, not with Veritmo
	"sd-ideogram": "-build",          // built on the machine: the `fix` says which download has the scripts
	"ffmpeg":      "package manager", // Linux: the page has no build of it; the system's is used
	"ffprobe":     "package manager",
}

// Everything the Environment report can list as missing is either installed from the installer page, with the feature that brings it said in the report, or says
// something else that serves a person who has only the download. The report is the real one of a server where nothing is installed.
func TestEverythingTheEnvironmentListsAsMissingCanBeInstalledOrSaysHowElse(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.look = func(string) (string, error) { return "", fmt.Errorf("not found") }
	s.blender = BinaryStatus{Name: "blender", Fix: "Blender is not installed: install Blender 4.2 or newer with your system package manager (for example: sudo pacman -S blender)"}
	t.Chdir(t.TempDir())                     // no third_party/ here: GSAP and the libraries are missing too
	t.Setenv("PATH", t.TempDir())            // Chrome is not asked through s.look but searched on the PATH, and whoever runs this may have one
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // nor the browser saved in the settings of this machine
	rep := getEnvironment(t, s, "")

	table, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	title := map[string]capability.Text{}
	for _, r := range table {
		title[r.ID] = r.Title
	}
	// the report lists what the tests of its own file say, and nothing is added to it without being decided here
	want := []string{"piper", "sd", "sd-ideogram", "ffmpeg", "ffprobe", "ace-lm", "ace-synth", "ace-server", "audiocpp_cli", "yt-dlp", "whisper-cli", "demucs", "kmd-generate", "nvidia-smi",
		"chrome", "blender", "gsap", "hyperframes-libs"}
	var got []string
	for _, b := range rep.Binaries {
		got = append(got, b.Name)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("the report lists %v: a program that is new there has to be installed from the page, or have its own way, in this test\nwas %v", got, want)
	}

	systems := []struct{ goos, goarch string }{{"linux", "amd64"}, {"windows", "amd64"}, {"darwin", "arm64"}}
	for _, b := range rep.Binaries {
		if b.Present || b.Fix == "" {
			t.Errorf("%s: with nothing installed it is missing and says what to do: %+v", b.Name, b)
		}
		for _, sys := range systems {
			ref, ok := setup.InstalledFrom(b.Name, sys.goos, sys.goarch)
			if ok {
				if ref.Base == (len(ref.Features) > 0) && !ref.Base {
					t.Errorf("%s on %s: installed from the page but with no feature and not in the base", b.Name, sys.goos)
				}
				for _, f := range ref.Features {
					if f.Title.ES == "" || f.Title.EN == "" || f.Title != title[f.ID] {
						t.Errorf("%s on %s: feature %s has the title %+v, the page shows %+v", b.Name, sys.goos, f.ID, f.Title, title[f.ID])
					}
				}
				continue
			}
			if need, other := otherWays[b.Name]; other {
				if sys.goos == "linux" && !strings.Contains(b.Fix, need) {
					t.Errorf("%s: its way of its own does not say %q to whoever has only the download: %q", b.Name, need, b.Fix)
				}
				continue
			}
			// no build of it for that system (the written gestures are Linux only): it says so, and does not send the person to a page that has nothing
			if fix := fixFor(b.Name, b.Fix, sys.goos); !strings.Contains(fix, "no build of it for this system") {
				t.Errorf("%s on %s: it is missing, the installer page does not install it there and the report says %q", b.Name, sys.goos, fix)
			}
		}
	}
}

// What the report says brings each program is what the page brings: the feature it names is the one that installs it ("3D scenes (Blender)" for Blender).
func TestTheReportNamesTheFeatureThatBringsBlenderChromeAndTheScripts(t *testing.T) {
	titles := func(name string) string {
		ref, ok := setup.InstalledFrom(name, "linux", "amd64")
		if !ok {
			t.Fatalf("%s: not installed from the page", name)
		}
		var out []string
		for _, f := range ref.Features {
			out = append(out, f.ID+"="+f.Title.EN)
		}
		return strings.Join(out, "|")
	}
	for name, want := range map[string]string{
		"blender":          "3d.blender=3D scenes (Blender)",
		"chrome":           "motion.chrome=Motion graphics (Chrome)",
		"gsap":             "motion.chrome=Motion graphics (Chrome)",
		"hyperframes-libs": "motion.chrome=Motion graphics (Chrome)",
		"whisper-cli":      "lyrics.whisper=Lyrics: Whisper, song recognition",
		// optional and unticked, with a function of its own: it does not come with every install
		"yt-dlp": "sources.yt-dlp=Bring in a video or a song from an address (yt-dlp)",
	} {
		if got := titles(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if ref, ok := setup.InstalledFrom("yt-dlp", "linux", "amd64"); !ok || ref.Base {
		t.Errorf("yt-dlp is a feature of its own, not part of the base: %+v %v", ref, ok)
	}
	if ref, ok := setup.InstalledFrom("ffmpeg", "windows", "amd64"); !ok || !ref.Base {
		t.Errorf("ffmpeg comes with every install where the page has a build of it: %+v %v", ref, ok)
	}
	if _, ok := setup.InstalledFrom("ffmpeg", "linux", "amd64"); ok {
		t.Error("on Linux the page has no build of ffmpeg: the system's is used")
	}
}

// The server of an install made with the page finds what the page installed: GSAP and the libraries are read from third_party/ of the folder it runs in.
func TestTheReportSeesWhatTheInstallerPageInstalls(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.look = func(string) (string, error) { return "", fmt.Errorf("not found") }
	dir := t.TempDir()
	t.Chdir(dir)
	rep := getEnvironment(t, s, "")
	if binByName(t, rep, "gsap").Present || binByName(t, rep, "hyperframes-libs").Present {
		t.Fatal("nothing installed: both are missing")
	}
	if err := os.MkdirAll("third_party/gsap", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("third_party/gsap/gsap.min.js", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rep = getEnvironment(t, s, ""); !binByName(t, rep, "gsap").Present {
		t.Error("GSAP is where the page puts it, and the report does not see it")
	}
}

// With the components release older than the program (a components.json from before GSAP was in it) the report does not send to the page for what the page does
// not install: where it would say "run veritmo setup", it says there is no build.
func TestTheReportDoesNotSendToThePageForWhatItsManifestLacks(t *testing.T) {
	m, err := components.LoadSource()
	if err != nil {
		t.Fatal(err)
	}
	var kept []components.Entry
	for _, e := range m.Components {
		if e.ID != "gsap" && e.ID != "hyperframes-libs" {
			kept = append(kept, e)
		}
	}
	m.Components = kept
	setup.UseLocalManifest(func() (components.Manifest, error) { return m, nil })
	t.Cleanup(func() { setup.UseLocalManifest(nil) })

	if _, ok := setup.InstalledFrom("gsap", "windows", "amd64"); ok {
		t.Fatal("the manifest has no gsap and the page is said to install it")
	}
	if got := fixFor("gsap", "bash scripts/get-gsap.sh", "windows"); strings.Contains(got, "veritmo setup") {
		t.Errorf("it sends to the page: %q", got)
	}
}
