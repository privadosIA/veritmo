package setup

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/components"
	"veritmo/internal/platform/machine"
)

// nvidiaVulkan is the server of the owner: an 8 GB NVIDIA card and a Vulkan loader.
func nvidiaVulkan() machine.Machine {
	m := nvidia8GB
	m.Vulkan = true
	return m
}

func variantOfItem(p Plan, id string) string {
	if it := item(p, id); it != nil {
		return it.Variant
	}
	return ""
}

func hasBlocker(p Plan, code string) bool { return problem(p.Blockers, code) != nil }

func feature(p Plan, id string) Feature {
	for _, f := range p.Features {
		if f.ID == id {
			return f
		}
	}
	return Feature{}
}

func TestAutomaticIsThePlanWithNoChoiceAndSoIsTheCardsOwnBackend(t *testing.T) {
	feats := []string{"pictures.sd15", "music.acestep", "music.heartmula-3b", "lyrics.whisper"}
	base := NewPlan(inputs(t, nvidiaVulkan(), 500*gb), Choices{Features: feats})
	for name, c := range map[string]Choices{
		"auto":          {Device: "auto", Features: feats},
		"gpu:0":         {Device: "gpu:0", Features: feats},
		"the own":       {Device: "auto", Backend: "cuda", Features: feats},
		"gpu:0 and own": {Device: "gpu:0", Backend: "cuda", Features: feats},
	} {
		got := NewPlan(inputs(t, nvidiaVulkan(), 500*gb), c)
		got.Device = base.Device // "gpu:0" is auto's first card: only the name of the choice may differ
		if !reflect.DeepEqual(base, got) {
			t.Errorf("%s: the plan is not the one with no choice:\n%+v\n%+v", name, base, got)
		}
	}
	if base.Device != "auto" || base.Backend != "cuda" || variantOfItem(base, "sd") != "cuda" {
		t.Errorf("automatic on an NVIDIA card: %q %q %q", base.Device, base.Backend, variantOfItem(base, "sd"))
	}
}

func TestCPUOnlyInstallsTheCPUArchivesOnAMachineWithACard(t *testing.T) {
	p := NewPlan(inputs(t, nvidiaVulkan(), 500*gb), Choices{Device: "cpu", Features: []string{"pictures.sd15", "music.acestep", "lyrics.whisper"}})
	if !p.Confirmable() {
		t.Fatalf("blockers: %+v", p.Blockers)
	}
	if p.Device != "cpu" || p.Backend != "cpu" {
		t.Errorf("device %q backend %q", p.Device, p.Backend)
	}
	for _, id := range []string{"sd", "acestep"} {
		if v := variantOfItem(p, id); v != "cpu" {
			t.Errorf("%s: variant %q, want cpu", id, v)
		}
	}
	for _, it := range p.Items {
		if it.Variant == "cuda" || it.Variant == "vulkan" {
			t.Errorf("no card backend with CPU only: %+v", it)
		}
	}
	if f := feature(p, "pictures.sd15"); f.Backend != "cpu" {
		t.Errorf("the feature says where it runs: %+v", f)
	}
}

func TestVulkanOnAnNvidiaCardKeepsCUDAForTheEnginesThatHaveNoVulkan(t *testing.T) {
	feats := []string{"pictures.sd15", "music.acestep", "music.diffrhythm2"}
	p := NewPlan(inputs(t, nvidiaVulkan(), 500*gb), Choices{Device: "gpu:0", Backend: "vulkan", Features: feats})
	if !p.Confirmable() {
		t.Fatalf("blockers: %+v", p.Blockers)
	}
	if p.Backend != "vulkan" || variantOfItem(p, "sd") != "vulkan" || variantOfItem(p, "acestep") != "vulkan" {
		t.Errorf("backend %q, sd %q, acestep %q", p.Backend, variantOfItem(p, "sd"), variantOfItem(p, "acestep"))
	}
	// the PyTorch service keeps the CUDA libtorch, and the line of the feature says why
	if v := variantOfItem(p, "libtorch"); v != "cuda" {
		t.Errorf("libtorch %q, want cuda: the service keeps the card's backend", v)
	}
	f := feature(p, "music.diffrhythm2")
	if f.Backend != "cuda" || !strings.Contains(f.Fallback.EN, "Vulkan") || !strings.Contains(f.Fallback.ES, "Vulkan") {
		t.Errorf("the fallback of the service: %+v", f)
	}
	if f := feature(p, "pictures.sd15"); f.Backend != "vulkan" || f.Verdict != "experimental" || f.Fallback.EN != "" {
		t.Errorf("sd on Vulkan: %+v", f)
	}
}

func TestAChoiceThatTheMachineCannotServeIsABlockerAndWritesNothing(t *testing.T) {
	two := nvidiaVulkan()
	two.GPUs = append(two.GPUs, two.GPUs[0])
	cases := []struct {
		name string
		m    machine.Machine
		c    Choices
		want string
	}{
		{"a card that is not there", nvidiaVulkan(), Choices{Device: "gpu:1"}, "bad-device"},
		{"a device that is not one", nvidiaVulkan(), Choices{Device: "tpu"}, "bad-device"},
		{"Metal on an NVIDIA card", nvidiaVulkan(), Choices{Device: "auto", Backend: "metal"}, "bad-backend"},
		{"Vulkan without a loader", nvidia8GB, Choices{Device: "auto", Backend: "vulkan"}, "bad-backend"},
		{"a backend with no card", nvidiaVulkan(), Choices{Device: "cpu", Backend: "vulkan"}, "bad-backend"},
		{"the second of two cards is fine", two, Choices{Device: "gpu:1"}, ""},
	}
	for _, c := range cases {
		c.c.Features = []string{"pictures.sd15"}
		p := NewPlan(inputs(t, c.m, 500*gb), c.c)
		if c.want == "" {
			if hasBlocker(p, "bad-device") || hasBlocker(p, "bad-backend") || p.Device != "gpu:1" {
				t.Errorf("%s: %+v %q", c.name, p.Blockers, p.Device)
			}
			continue
		}
		b := problem(p.Blockers, c.want)
		if b == nil || b.Text.ES == "" || b.Text.EN == "" || p.Confirmable() {
			t.Errorf("%s: want the blocker %s in both languages: %+v", c.name, c.want, p.Blockers)
		}
	}
	// a card that is not there says what the machine has
	if b := problem(NewPlan(inputs(t, nvidiaVulkan(), 500*gb), Choices{Device: "gpu:3"}).Blockers, "bad-device"); b == nil || !strings.Contains(b.Text.EN, "one graphic card") {
		t.Errorf("it says what the machine has: %+v", b)
	}
}

func TestTheChoiceChangesWhatIsPreselectedAndWhatItWeighs(t *testing.T) {
	in := inputs(t, nvidiaVulkan(), 500*gb)
	// the CUDA archives are the heavy ones, as in a release
	for i, e := range in.Manifest.Components {
		if e.Variant == "cuda" && e.Origin != components.OriginNuGet {
			in.Manifest.Components[i].Size = 600 << 20
		}
		if e.Variant == "cpu" && e.Origin != components.OriginNuGet && (e.ID == "sd" || e.ID == "acestep") {
			in.Manifest.Components[i].Size = 15 << 20
		}
	}
	feats := []string{"pictures.sd15", "music.acestep"}
	auto := NewPlan(in, Choices{Features: feats})
	cpu := NewPlan(in, Choices{Device: "cpu", Features: feats})
	if cpu.NeededBytes >= auto.NeededBytes {
		t.Errorf("the CPU archives weigh less: CPU %d, automatic %d", cpu.NeededBytes, auto.NeededBytes)
	}
	// preselected follows the verdict of the device: sd15 is a yes on the card and only slow on the CPU
	if !feature(auto, "pictures.sd15").Preselected || feature(cpu, "pictures.sd15").Preselected {
		t.Errorf("preselection: auto %+v, cpu %+v", feature(auto, "pictures.sd15"), feature(cpu, "pictures.sd15"))
	}
	// what has no CPU build is not available there, and is never preselected
	if f := feature(NewPlan(in, Choices{Device: "cpu"}), "music.heartmula-3b"); f.Preselected || f.Verdict == "yes" {
		t.Errorf("a PyTorch service on the CPU: %+v", f)
	}
}

func TestBuildCommandsFollowTheChoice(t *testing.T) {
	cases := []struct {
		name string
		c    Choices
		want string
		not  string
	}{
		{"CPU only on an NVIDIA machine", Choices{Device: "cpu"}, "BACKEND=cpu bash scripts/build-sd.sh", "BACKEND=cuda"},
		{"Vulkan on an NVIDIA machine", Choices{Device: "gpu:0", Backend: "vulkan"}, "BACKEND=vulkan bash scripts/build-sd.sh", "BACKEND=cuda"},
		{"automatic", Choices{}, "BACKEND=cuda bash scripts/build-sd.sh", "BACKEND=cpu"},
	}
	for _, c := range cases {
		c.c.Build, c.c.Features = true, []string{"pictures.sd15", "music.acestep"}
		p := NewPlan(inputs(t, nvidiaVulkan(), 500*gb), c.c)
		joined := strings.Join(p.Commands, "\n")
		if !strings.Contains(joined, c.want) || strings.Contains(joined, c.not) || !strings.Contains(joined, strings.Replace(c.want, "build-sd", "build-acestep", 1)) {
			t.Errorf("%s:\n%s", c.name, joined)
		}
	}
}

func TestInstallingWithCPUOnlyTakesTheCPUArchiveFromTheOneThatCarriesTheProgramsAndDownloadsNothing(t *testing.T) {
	in := inputs(t, nvidiaVulkan(), 500*gb)
	p := NewPlan(in, Choices{Device: "cpu", Dir: t.TempDir(), Features: []string{"pictures.sd15"}})
	sd := item(p, "sd")
	if sd == nil || sd.Variant != "cpu" {
		t.Fatalf("the plan has the CPU archive of sd: %+v", sd)
	}
	// the archive that carries its programs has that file, by the name its address gives it
	name := "sd-" + p.System + "-" + p.Arch + "-" + sd.Variant + ".tar.gz" // the source manifest has no addresses: a release names them so
	s := newServer(t)
	arc := tarGz(t, entry{"sd", "#!/bin/sh\necho cpu\n", 0o755})
	s.set("/"+name, arc)
	bundle := t.TempDir()
	if err := os.WriteFile(filepath.Join(bundle, name), arc, 0o644); err != nil {
		t.Fatal(err)
	}
	only := Plan{Mode: ModeNative, Dir: p.Dir, Items: []Item{*sd}}
	only.Items[0].Kind = "archive" // a release has an address with an extension; the source manifest has none
	only.Items[0].URL, only.Items[0].SHA256, only.Items[0].Size = s.URL+"/"+name, sum256(arc), int64(len(arc))
	if err := Run(context.Background(), only, Options{ComponentsDir: bundle}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(p.Dir, "bin", "sd")); err != nil || !strings.Contains(string(b), "cpu") {
		t.Errorf("the CPU program is installed: %v %q", err, b)
	}
	if n := s.count("/" + name); n != 0 {
		t.Errorf("nothing is downloaded, %d requests", n)
	}
}

// ---- what is downloaded, with its weight (3b.1)

// releaseInputs is inputs with the addresses and sizes of a release: the CUDA archives are the heavy ones.
func releaseInputs(t *testing.T, m machine.Machine) Inputs {
	in := inputs(t, m, 500*gb)
	for i, e := range in.Manifest.Components {
		if e.Origin == components.OriginNuGet {
			continue
		}
		if e.Origin == components.OriginBuilt {
			in.Manifest.Components[i].URL = "https://example.test/dl/" + e.ID + "-" + e.System + "-" + e.Arch + "-" + e.Variant + ".tar.gz"
		}
		switch {
		case e.Variant == "cuda":
			in.Manifest.Components[i].Size = 600 << 20
		case e.ID == "sd" || e.ID == "acestep":
			in.Manifest.Components[i].Size = 15 << 20
		}
	}
	return in
}

func nonModelSizes(p Plan) (sum int64) {
	for _, it := range p.Items {
		if it.Kind != "model" {
			sum += it.Size
		}
	}
	return
}

func TestTheProgramsOfAPlanAddUpToWhatTheListShows(t *testing.T) {
	in := releaseInputs(t, nvidiaVulkan())
	p := NewPlan(in, Choices{Features: []string{"pictures.sd15", "lyrics.whisper", "video.narration-piper"}})
	if p.ProgramBytes == 0 || p.ProgramBytes != nonModelSizes(p) {
		t.Errorf("the total is the sum of the lines: %d against %d", p.ProgramBytes, nonModelSizes(p))
	}
	if p.ProgramDownloadBytes != p.ProgramBytes || len(p.ProgramUnknown) != 0 {
		t.Errorf("nothing comes with an archive and every size is known: %d %d %v", p.ProgramDownloadBytes, p.ProgramBytes, p.ProgramUnknown)
	}
	for _, it := range p.Items {
		if it.Bundled {
			t.Errorf("no archive carries it: %+v", it)
		}
	}
}

func TestASizeThatIsNotKnownIsSaidAndNotCountedAsZeroSilently(t *testing.T) {
	in := releaseInputs(t, nvidiaVulkan())
	for i, e := range in.Manifest.Components {
		if e.ID == "whisper-cli" {
			in.Manifest.Components[i].Size = 0
		}
	}
	p := NewPlan(in, Choices{Features: []string{"pictures.sd15", "lyrics.whisper"}})
	if !slices.Contains(p.ProgramUnknown, "whisper-cli") {
		t.Errorf("it names the program with no size: %v", p.ProgramUnknown)
	}
	if p.ProgramBytes != nonModelSizes(p) {
		t.Errorf("the total holds only what has a size: %d against %d", p.ProgramBytes, nonModelSizes(p))
	}
}

func TestWhatComesWithTheReleaseArchiveIsMarkedAndIsNoDownload(t *testing.T) {
	in := releaseInputs(t, nvidiaVulkan())
	bundle := t.TempDir()
	write := func(name string, size int) {
		if err := os.WriteFile(filepath.Join(bundle, name), make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// the CUDA archive of sd is there with the size the manifest says (a small one for the test); the one of acestep is there too, with another size, so it is another file
	write("sd-linux-x64-cuda.tar.gz", 600<<20/1024)
	in.ComponentsDir = bundle
	for i, e := range in.Manifest.Components {
		if e.ID == "sd" && e.Variant == "cuda" && e.System == "linux" {
			in.Manifest.Components[i].Size = 600 << 20 / 1024
		}
		if e.ID == "acestep" && e.Variant == "cuda" && e.System == "linux" {
			in.Manifest.Components[i].Size = 600 << 20 / 1024
		}
	}
	write("acestep-linux-x64-cuda.tar.gz", 7)
	p := NewPlan(in, Choices{Features: []string{"pictures.sd15", "music.acestep"}})
	sd, ac := item(p, "sd"), item(p, "acestep")
	if sd == nil || ac == nil || !sd.Bundled || ac.Bundled {
		t.Fatalf("sd comes with the archive, acestep (another size) does not: %+v %+v", sd, ac)
	}
	if p.ProgramDownloadBytes != p.ProgramBytes-sd.Size || p.ProgramBytes != nonModelSizes(p) {
		t.Errorf("the download total leaves out what comes with the archive: download %d, programs %d, sd %d", p.ProgramDownloadBytes, p.ProgramBytes, sd.Size)
	}
	if p.NeededBytes < p.ProgramBytes {
		t.Errorf("it still takes room on disk: %d", p.NeededBytes)
	}
	// a model is never marked as coming with it
	for _, it := range p.Items {
		if it.Kind == "model" && it.Bundled {
			t.Errorf("a model: %+v", it)
		}
	}
}

func TestEachOptionOfTheChoiceWeighsWhatItsProgramsWeighAndItChangesWithTheFeatures(t *testing.T) {
	in := releaseInputs(t, nvidiaVulkan())
	weights := func(feats ...string) map[string]DeviceWeight {
		out := map[string]DeviceWeight{}
		for _, w := range DeviceWeights(in, Choices{Features: feats}) {
			out[w.ID] = w
		}
		return out
	}
	w := weights("pictures.sd15", "music.acestep")
	opts := DeviceOptions(in.Machine)
	if len(w) != len(opts) {
		t.Fatalf("one weight for each option: %d against %d", len(w), len(opts))
	}
	cuda, vk, cpu := w["gpu:0/cuda"], w["gpu:0/vulkan"], w["cpu"]
	if !(cuda.ProgramBytes > vk.ProgramBytes && vk.ProgramBytes >= cpu.ProgramBytes) || cuda.ProgramBytes-cpu.ProgramBytes < 2*(600<<20-15<<20) {
		t.Errorf("CUDA weighs more than Vulkan and CPU by the difference of the archives: %d %d %d", cuda.ProgramBytes, vk.ProgramBytes, cpu.ProgramBytes)
	}
	if w["auto"].ProgramBytes != cuda.ProgramBytes {
		t.Errorf("automatic on an NVIDIA card is CUDA: %d against %d", w["auto"].ProgramBytes, cuda.ProgramBytes)
	}
	// other features, other weights
	if one := weights("pictures.sd15"); one["gpu:0/cuda"].ProgramBytes >= cuda.ProgramBytes {
		t.Errorf("fewer features, fewer bytes: %d against %d", one["gpu:0/cuda"].ProgramBytes, cuda.ProgramBytes)
	}
}

func TestThePlanOfTheServerCarriesTheWeightsOfTheOptions(t *testing.T) {
	f := &fakeEnv{mach: nvidiaVulkan()}
	s, h := newTestServer(t, f)
	var p Plan
	decode(t, call(h, s, "POST", "/setup/api/plan", Choices{Mode: ModeNative, Dir: f.dir, Features: []string{"pictures.sd15"}}), &p)
	if len(p.DeviceWeights) != len(DeviceOptions(f.mach)) || p.DeviceWeights[0].ID != "auto" {
		t.Errorf("device weights: %+v", p.DeviceWeights)
	}
	if p.ProgramBytes == 0 {
		t.Errorf("the plan says what its programs weigh: %+v", p)
	}
}

func TestCPUOnlyOnAMacSaysThereIsNoCPUArchiveOfSd(t *testing.T) {
	apple := machine.Machine{OS: "darwin", Arch: "arm64", RAMMB: 16384,
		GPUs: []machine.GPU{{Vendor: machine.VendorApple, Name: "Apple M4", VRAMMB: ip(12288), Backend: machine.BackendMetal}}}
	in := inputs(t, apple, 500*gb)
	auto := NewPlan(in, Choices{Features: []string{"pictures.sd15"}})
	if variantOfItem(auto, "sd") != "metal" || !auto.Confirmable() {
		t.Fatalf("automatic on a Mac is Metal: %q %+v", variantOfItem(auto, "sd"), auto.Blockers)
	}
	cpu := NewPlan(in, Choices{Device: "cpu", Features: []string{"pictures.sd15"}})
	b := problem(cpu.Blockers, "no-archive")
	if b == nil || !strings.Contains(b.Text.EN, "cpu") || !strings.Contains(b.Text.ES, "cpu") || cpu.Confirmable() {
		t.Errorf("CPU only on a Mac has no archive of sd and says so, in both languages: %+v", cpu.Blockers)
	}
}
