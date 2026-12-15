package setup

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"veritmo/internal/platform/machine"
)

// the big machine of the tests: one card of 24 GB, so that nearly everything fits
var bigNVIDIA = machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 65536, Cores: 16,
	GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX 4090", VRAMMB: ip(24564), Backend: machine.BackendCUDA, Driver: "570.133.07"}}}

// unattended runs the install the way the command does and gives back what it printed and the status it would exit with (0 when it went well).
func unattended(t *testing.T, f *fakeEnv, o UnattendedOptions) (out string, code int) {
	t.Helper()
	s, _ := newTestServer(t, f)
	if o.Dir == "" {
		o.Dir = f.dir
	}
	var buf bytes.Buffer
	err := s.RunUnattended(context.Background(), o, &buf)
	var ee *ExitError
	if errors.As(err, &ee) {
		return buf.String() + "\n" + err.Error(), ee.Code
	}
	if err != nil {
		t.Fatalf("an error with no status: %v", err)
	}
	return buf.String(), 0
}

func installing(out string) []string {
	for _, l := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(l, "Installing: "); ok {
			return strings.Split(rest, ", ")
		}
	}
	return nil
}

func TestUnattendedInstallsTheEssentialPackageByDefault(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	out, code := unattended(t, f, UnattendedOptions{})
	if code != 0 {
		t.Fatalf("status %d:\n%s", code, out)
	}
	if f.ran.Load() != 1 {
		t.Fatalf("Run was called %d times, not once", f.ran.Load())
	}
	got := installing(out)
	for _, id := range EssentialFeatures {
		found := false
		for _, g := range got {
			found = found || g == id
		}
		if !found {
			t.Errorf("%s is not installed by default: %v", id, got)
		}
	}
	for _, g := range got {
		found := false
		for _, id := range EssentialFeatures {
			found = found || g == id
		}
		if !found {
			t.Errorf("%s is not essential and was installed by default", g)
		}
	}
	for _, want := range []string{"unattended install", "Folder:", "Done in", "Installed:"} {
		if !strings.Contains(out, want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Error("the output carries terminal escape sequences")
	}
	if f.finished.Load() != 0 {
		t.Error("an unattended install must not start the server: that is the service's job")
	}
}

func TestUnattendedAllIsWhatTheMachineSupports(t *testing.T) {
	f := &fakeEnv{mach: bigNVIDIA}
	out, code := unattended(t, f, UnattendedOptions{Features: "all"})
	if code != 0 {
		t.Fatalf("status %d:\n%s", code, out)
	}
	ess, _ := unattended(t, &fakeEnv{mach: bigNVIDIA}, UnattendedOptions{})
	if len(installing(out)) <= len(installing(ess)) {
		t.Errorf("all (%d features) is not more than the essentials (%d)", len(installing(out)), len(installing(ess)))
	}
	// a licence that asks for an explicit acceptance is not part of "all" unless it was given, and the output says so
	for _, id := range installing(out) {
		if id == "3d.stable-fast-3d" {
			t.Error("Stable Fast 3D was installed by `all` without its licence accepted")
		}
	}
	if !strings.Contains(out, "Not included: 3d.stable-fast-3d") || !strings.Contains(out, "--accept-licence stability-community") {
		t.Errorf("it does not say that Stable Fast 3D was left out and how to add it:\n%s", out)
	}
	with, code := unattended(t, &fakeEnv{mach: bigNVIDIA}, UnattendedOptions{Features: "all", Accepted: []string{"stability-community"}})
	if code != 0 {
		t.Fatalf("with the acceptance: status %d:\n%s", code, with)
	}
	found := false
	for _, id := range installing(with) {
		found = found || id == "3d.stable-fast-3d"
	}
	if !found {
		t.Errorf("with the acceptance, `all` does not include Stable Fast 3D:\n%s", with)
	}
}

func TestUnattendedTheFeaturesYouNameAreTheOnesInstalled(t *testing.T) {
	f := &fakeEnv{mach: bigNVIDIA}
	out, code := unattended(t, f, UnattendedOptions{Features: "pictures.sd15, lyrics.whisper"})
	if code != 0 {
		t.Fatalf("status %d:\n%s", code, out)
	}
	if got := strings.Join(installing(out), ","); got != "pictures.sd15,lyrics.whisper" {
		t.Errorf("installing %q", got)
	}
}

func TestUnattendedAnUnknownFeatureIsAUsageErrorAndDownloadsNothing(t *testing.T) {
	f := &fakeEnv{mach: bigNVIDIA}
	out, code := unattended(t, f, UnattendedOptions{Features: "pictures.sd15,pictures.sd-1-5"})
	if code != ExitUsage {
		t.Fatalf("status %d, want %d:\n%s", code, ExitUsage, out)
	}
	if !strings.Contains(out, "pictures.sd-1-5") {
		t.Errorf("the error does not name the feature: %s", out)
	}
	if f.ran.Load() != 0 {
		t.Error("it ran")
	}
}

func TestUnattendedALicenceNotAcceptedStopsBeforeDownloading(t *testing.T) {
	f := &fakeEnv{mach: bigNVIDIA}
	out, code := unattended(t, f, UnattendedOptions{Features: "pictures.sd15,3d.stable-fast-3d"})
	if code != ExitUsage {
		t.Fatalf("status %d, want %d:\n%s", code, ExitUsage, out)
	}
	if !strings.Contains(out, "--accept-licence stability-community") {
		t.Errorf("it does not say how to accept:\n%s", out)
	}
	if f.ran.Load() != 0 {
		t.Error("something was downloaded without the acceptance")
	}
	f2 := &fakeEnv{mach: bigNVIDIA}
	out, code = unattended(t, f2, UnattendedOptions{Features: "pictures.sd15,3d.stable-fast-3d", Accepted: []string{"stability-community"}})
	if code == ExitUsage {
		t.Errorf("with the acceptance it is still refused:\n%s", out)
	}
}

func TestUnattendedNotEnoughDiskStopsBeforeDownloading(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, free: 1 << 20}
	out, code := unattended(t, f, UnattendedOptions{})
	if code != ExitFailed {
		t.Fatalf("status %d, want %d:\n%s", code, ExitFailed, out)
	}
	if !strings.Contains(out, "nothing was downloaded") {
		t.Errorf("it does not say that nothing was downloaded:\n%s", out)
	}
	if f.ran.Load() != 0 {
		t.Error("it ran")
	}
}

func TestUnattendedNoReleaseIsAFailureNotAnInstall(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, manErr: errors.New("no release")}
	out, code := unattended(t, f, UnattendedOptions{})
	if code != ExitFailed || f.ran.Load() != 0 {
		t.Errorf("status %d, ran %d:\n%s", code, f.ran.Load(), out)
	}
}

func TestUnattendedTheBackendIsCheckedAgainstTheMachine(t *testing.T) {
	for _, c := range []struct {
		name    string
		mach    machine.Machine
		backend string
		want    int
	}{
		{"cuda on a machine with no card", noGPU, "cuda", ExitUsage},
		{"metal on an NVIDIA machine", nvidia8GB, "metal", ExitUsage},
		{"a backend that does not exist", nvidia8GB, "opencl", ExitUsage},
		{"cuda on an NVIDIA card", nvidia8GB, "cuda", 0},
		{"auto", nvidia8GB, "auto", 0},
		{"cpu", nvidia8GB, "cpu", 0},
	} {
		f := &fakeEnv{mach: c.mach}
		out, code := unattended(t, f, UnattendedOptions{Backend: c.backend})
		if code != c.want {
			t.Errorf("%s: status %d, want %d:\n%s", c.name, code, c.want, out)
		}
		if c.want != 0 && f.ran.Load() != 0 {
			t.Errorf("%s: it ran", c.name)
		}
	}
}

func TestUnattendedAFailedRunIsResumable(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, runErr: errors.New("the network went away")}
	out, code := unattended(t, f, UnattendedOptions{})
	if code != ExitFailed {
		t.Fatalf("status %d, want %d:\n%s", code, ExitFailed, out)
	}
	if !strings.Contains(out, "the network went away") || !strings.Contains(out, "goes on from there") {
		t.Errorf("it does not say why, and that running it again resumes:\n%s", out)
	}
}

func TestUnattendedSpeaksSpanishWhenAskedTo(t *testing.T) {
	out, code := unattended(t, &fakeEnv{mach: nvidia8GB}, UnattendedOptions{Lang: "es"})
	if code != 0 || !strings.Contains(out, "instalación desatendida") || !strings.Contains(out, "Hecho en") {
		t.Errorf("status %d:\n%s", code, out)
	}
}

func TestUnattendedBuildInstallsNoEngineAndPrintsTheCommands(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	out, code := unattended(t, f, UnattendedOptions{Build: true, Features: "pictures.sd15"})
	if code != 0 {
		t.Fatalf("status %d:\n%s", code, out)
	}
	if !strings.Contains(out, "build") || !strings.Contains(out, "scripts/build-sd.sh") {
		t.Errorf("it does not print the commands that build the engines:\n%s", out)
	}
}

func TestUnattendedAProgressLineIsOneLineEachAndPlain(t *testing.T) {
	var buf bytes.Buffer
	p := newTextProgress(&buf)
	p(Progress{Item: "sd", Phase: PhaseDownload, Step: StepDownload, Done: 10, Total: 100})
	p(Progress{Item: "sd", Phase: PhaseDownload, Step: StepDownload, Done: 12, Total: 100}) // same tenth: nothing new to say
	p(Progress{Item: "sd", Phase: PhaseDownload, Step: StepDownload, Done: 55, Total: 100})
	p(Progress{Item: "sd", Phase: PhaseVerify, Step: StepVerify})
	p(Progress{Item: "sd", Phase: PhaseVerify, Step: StepVerify}) // repeated: nothing
	p(Progress{Item: "sd", Phase: PhaseDone})
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("%d lines, want 4:\n%s", len(lines), buf.String())
	}
	if strings.Contains(buf.String(), "\x1b") || strings.Contains(buf.String(), "\r") {
		t.Error("the progress carries control characters")
	}
}

// H3's licence is accepted whole: without --accept-licence the unattended install says the territory, the policy and how to ask MiniMax for a licence, how to
// accept, and downloads nothing; with it, it goes on.
func TestUnattendedH3SaysItsWholeLicenceBeforeAskingForTheAcceptance(t *testing.T) {
	f := &fakeEnv{mach: bigNVIDIA}
	out, code := unattended(t, f, UnattendedOptions{Features: "video.minimax-h3-q4"})
	if code != ExitUsage {
		t.Fatalf("status %d, want %d:\n%s", code, ExitUsage, out)
	}
	for _, part := range []string{"MiniMax H3 Community License (2026-08-02)", "European Union", "Acceptable Use Policy", "can ask MiniMax for a licence", "--accept-licence minimax-h3-community"} {
		if !strings.Contains(out, part) {
			t.Errorf("the refusal says %q:\n%s", part, out)
		}
	}
	if f.ran.Load() != 0 {
		t.Error("something was downloaded without the acceptance")
	}
	f2 := &fakeEnv{mach: bigNVIDIA}
	out, code = unattended(t, f2, UnattendedOptions{Features: "video.minimax-h3-q4", Accepted: []string{"minimax-h3-community"}})
	if code == ExitUsage {
		t.Errorf("with the acceptance it is still refused:\n%s", out)
	}
}

func TestUnattendedAllNeverIncludesH3WithoutItsAcceptance(t *testing.T) {
	out, code := unattended(t, &fakeEnv{mach: bigNVIDIA}, UnattendedOptions{Features: "all"})
	if code == ExitUsage || !strings.Contains(out, "Not included: video.minimax-h3-q4") || !strings.Contains(out, "--accept-licence minimax-h3-community") {
		t.Errorf("H3 is left out of \"all\" and says how to accept it (code %d):\n%s", code, out)
	}
}
