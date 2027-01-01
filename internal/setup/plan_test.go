package setup

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/components"
	"veritmo/internal/platform/machine"
	"veritmo/internal/server/modelcat"
)

func ip(v int) *int { return &v }

func table(t *testing.T) capability.Table {
	t.Helper()
	tb, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

// manifest is the source manifest with a size on every archive, as a release has: the plan adds the sizes up.
func manifest(t *testing.T, size int64) components.Manifest {
	t.Helper()
	m, err := components.LoadSource()
	if err != nil {
		t.Fatal(err)
	}
	for i := range m.Components {
		if m.Components[i].Origin != components.OriginNuGet && m.Components[i].Size == 0 {
			m.Components[i].Size = size
		}
	}
	return m
}

const gb = 1 << 30

func inputs(t *testing.T, m machine.Machine, free uint64) Inputs {
	return Inputs{Machine: m, Table: table(t), Manifest: manifest(t, 100<<20), Catalog: catalogModels(), FreeBytes: free, DockerFound: true}
}

var (
	noGPU     = machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 16384, Cores: 8}
	nvidia8GB = machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 32768, Cores: 16,
		GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX 4070 Laptop", VRAMMB: ip(8188), Backend: machine.BackendCUDA, Driver: "570.133.07"}}}
	amdWindows = machine.Machine{OS: "windows", Arch: "amd64", RAMMB: 32768, Cores: 16,
		GPUs: []machine.GPU{{Vendor: machine.VendorAMD, Name: "RX 7900 GRE", VRAMMB: ip(16384), Backend: machine.BackendVulkan, Experimental: true}}}
)

func item(p Plan, id string) *Item {
	for i := range p.Items {
		if p.Items[i].ID == id {
			return &p.Items[i]
		}
	}
	return nil
}

func problem(ps []Problem, code string) *Problem {
	for i := range ps {
		if ps[i].Code == code {
			return &ps[i]
		}
	}
	return nil
}

func TestPlanForAMachineWithoutAGPUUsesTheCPUBuilds(t *testing.T) {
	p := NewPlan(inputs(t, noGPU, 50*gb), Choices{Mode: ModeNative, Dir: "/opt/veritmo", Features: []string{"pictures.sd15", "lyrics.whisper"}})
	if p.Backend != "cpu" || p.System != "linux" || p.Arch != "x64" {
		t.Fatalf("backend %q system %q arch %q", p.Backend, p.System, p.Arch)
	}
	sd := item(p, "sd")
	if sd == nil || sd.Variant != "cpu" || sd.Dest != "bin" {
		t.Fatalf("sd: %+v", sd)
	}
	if w := item(p, "whisper-cli"); w == nil || w.Variant != "cpu" {
		t.Errorf("whisper-cli: %+v", w)
	}
	if !p.Confirmable() {
		t.Errorf("blockers: %+v", p.Blockers)
	}
	if m := item(p, "sd-1-5"); m == nil || m.Kind != "model" || m.Size <= 0 || m.Dest != "models" {
		t.Errorf("the model of the picture feature: %+v", m)
	}
	// every row is listed with its verdict, chosen or not
	if len(p.Features) != len(table(t)) {
		t.Errorf("features %d, rows %d", len(p.Features), len(table(t)))
	}
}

func TestPlanForNVIDIAChoosesCUDAAndTheLibtorchOfCUDA(t *testing.T) {
	p := NewPlan(inputs(t, nvidia8GB, 200*gb), Choices{Mode: ModeNative, Dir: "/d", Features: []string{"pictures.sd15", "music.heartmula-3b", "3d.triposr"}})
	if p.Backend != "cuda" {
		t.Fatalf("backend %q", p.Backend)
	}
	if sd := item(p, "sd"); sd == nil || sd.Variant != "cuda" {
		t.Errorf("sd: %+v", sd)
	}
	lt := item(p, "libtorch")
	if lt == nil || lt.Variant != "cuda" || lt.Kind != "nuget" || len(lt.Packages) < 10 {
		t.Fatalf("libtorch: %+v", lt)
	}
	if !slices.Contains(lt.Features, "music.heartmula-3b") || !slices.Contains(lt.Features, "3d.triposr") {
		t.Errorf("one libtorch serves both services: %v", lt.Features)
	}
	for _, id := range []string{"heartmula", "triposr"} {
		if s := item(p, id); s == nil || s.Variant != "managed" || s.Dest != "bin/services/"+id {
			t.Errorf("%s: %+v", id, s)
		}
	}
}

func TestPlanForNVIDIAWithoutCUDAFeaturesFallsBackToCPULibtorch(t *testing.T) {
	p := NewPlan(inputs(t, noGPU, 200*gb), Choices{Features: []string{"music.diffrhythm2"}})
	if lt := item(p, "libtorch"); lt == nil || lt.Variant != "cpu" {
		t.Errorf("libtorch on a machine without a card: %+v", lt)
	}
}

func TestPlanForAMDOnWindowsUsesVulkanAndSaysItIsExperimental(t *testing.T) {
	p := NewPlan(inputs(t, amdWindows, 100*gb), Choices{Dir: `C:\Veritmo`, Features: []string{"pictures.sd15", "video.realesrgan-rife"}})
	if p.Backend != "vulkan" || p.System != "windows" {
		t.Fatalf("backend %q system %q", p.Backend, p.System)
	}
	if sd := item(p, "sd"); sd == nil || sd.Variant != "vulkan" {
		t.Errorf("sd: %+v", sd)
	}
	if item(p, "realesrgan") == nil || item(p, "rife") == nil {
		t.Errorf("the upscalers are Vulkan programs: %+v", p.Items)
	}
	if item(p, "ffmpeg") == nil {
		t.Error("Windows gets ffmpeg from the manifest")
	}
	for _, f := range p.Features {
		if f.ID == "pictures.sd15" && f.Verdict != capability.Experimental && f.Verdict != capability.Yes && f.Verdict != capability.Tight {
			t.Errorf("sd15 on an AMD card: %q", f.Verdict)
		}
	}
}

func TestOneComponentServesManyFeatures(t *testing.T) {
	p := NewPlan(inputs(t, nvidia8GB, 200*gb), Choices{Features: []string{"pictures.sd15", "pictures.sd-turbo", "video.wan22-5b-q4"}})
	n := 0
	for _, it := range p.Items {
		if it.ID == "sd" {
			n++
			if len(it.Features) != 3 {
				t.Errorf("sd serves 3 features: %v", it.Features)
			}
		}
	}
	if n != 1 {
		t.Errorf("sd appears %d times", n)
	}
}

func TestPlanDiskCheck(t *testing.T) {
	in := inputs(t, nvidia8GB, 1*gb)
	p := NewPlan(in, Choices{Features: []string{"pictures.sd15"}})
	b := problem(p.Blockers, "no-disk")
	if b == nil || b.Missing == 0 || p.Confirmable() {
		t.Fatalf("1 GB free for a model of several: %+v", p.Blockers)
	}
	if !strings.Contains(b.Text.EN, "missing") || !strings.Contains(b.Text.ES, "faltan") {
		t.Errorf("the refusal says how much is missing, in both languages: %+v", b.Text)
	}
	need := uint64(p.NeededBytes)
	// 95 % of the free space: allowed, with a warning
	p = NewPlan(inputs(t, nvidia8GB, need*100/95), Choices{Features: []string{"pictures.sd15"}})
	if problem(p.Blockers, "no-disk") != nil || problem(p.Warnings, "disk-nearly-full") == nil {
		t.Errorf("at 95%%: blockers %+v warnings %+v", p.Blockers, p.Warnings)
	}
	// plenty
	p = NewPlan(inputs(t, nvidia8GB, need*3), Choices{Features: []string{"pictures.sd15"}})
	if !p.Confirmable() || len(p.Warnings) != 0 {
		t.Errorf("plenty of room: blockers %+v warnings %+v", p.Blockers, p.Warnings)
	}
}

func TestStableFast3DNeedsItsAcceptance(t *testing.T) {
	in := inputs(t, nvidia8GB, 200*gb)
	p := NewPlan(in, Choices{Features: []string{"3d.stable-fast-3d"}})
	if problem(p.Blockers, "licence-not-accepted") == nil || p.Confirmable() {
		t.Fatalf("without the acceptance: %+v", p.Blockers)
	}
	p = NewPlan(in, Choices{Features: []string{"3d.stable-fast-3d"}, Accepted: []string{"stability-community"}})
	if !p.Confirmable() || len(p.LocalBuilds) != 1 || !strings.Contains(p.LocalBuilds[0].Command, "get-services.sh") {
		t.Errorf("with it: blockers %+v builds %+v", p.Blockers, p.LocalBuilds)
	}
	var note *LicenceNote
	for i := range p.Licences {
		if p.Licences[i].ID == "stability-community" {
			note = &p.Licences[i]
		}
	}
	if note == nil || !note.Accepted {
		t.Errorf("the licence is listed as accepted: %+v", p.Licences)
	}
	if item(p, "stable-fast-3d") != nil {
		t.Error("Stable Fast 3D is never downloaded: it is built on the machine")
	}
}

func TestChosenFeatureThatDoesNotFitIsStillInstalled(t *testing.T) {
	p := NewPlan(inputs(t, noGPU, 500*gb), Choices{Features: []string{"video.wan22-a14b-q4"}})
	var f *Feature
	for i := range p.Features {
		if p.Features[i].ID == "video.wan22-a14b-q4" {
			f = &p.Features[i]
		}
	}
	if f == nil || !f.Selected || f.Preselected || (f.Verdict != capability.No && f.Verdict != capability.CPUImpracticalV) {
		t.Fatalf("a big video model on a machine without a card: %+v", f)
	}
	if item(p, "sd") == nil || !p.Confirmable() {
		t.Errorf("it is installed anyway: blockers %+v", p.Blockers)
	}
}

func TestDockerModeNeedsDocker(t *testing.T) {
	in := inputs(t, nvidia8GB, 200*gb)
	in.DockerFound = false
	if p := NewPlan(in, Choices{Mode: ModeDocker, Features: []string{"pictures.sd15"}}); problem(p.Blockers, "no-docker") == nil {
		t.Errorf("Docker mode without Docker: %+v", p.Blockers)
	}
	if p := NewPlan(in, Choices{Mode: ModeNative, Features: []string{"pictures.sd15"}}); problem(p.Blockers, "no-docker") != nil {
		t.Error("native mode does not need Docker")
	}
}

// In Docker mode the programs are inside the images: the plan asks for no archive of them, so a release that has none for this system (or no
// release at all) does not stop it.
func TestDockerModeAsksForNoArchive(t *testing.T) {
	in := inputs(t, nvidia8GB, 200*gb)
	in.Manifest = components.Manifest{} // no release: nothing to download
	p := NewPlan(in, Choices{Mode: ModeDocker, Features: []string{"pictures.sd15"}})
	if problem(p.Blockers, "no-archive") != nil {
		t.Errorf("Docker mode asked for an archive: %+v", p.Blockers)
	}
	for _, it := range p.Items {
		if it.Kind != "model" {
			t.Errorf("Docker mode would download the program %s", it.ID)
		}
	}
	native := NewPlan(in, Choices{Mode: ModeNative, Features: []string{"pictures.sd15"}})
	if problem(native.Blockers, "no-archive") == nil {
		t.Error("a native install of ready-made programs still needs their archives")
	}
}

// Docker cannot use the Apple GPU: on a Mac the plan says so and does not let Docker mode go on; the native install is not touched.
func TestDockerModeOnAMacIsRefusedWithTheReason(t *testing.T) {
	mac := machine.Machine{OS: "darwin", Arch: "arm64", RAMMB: 16384, Cores: 10,
		GPUs: []machine.GPU{{Vendor: machine.VendorApple, Name: "Apple M4", VRAMMB: ip(12288), Backend: machine.BackendMetal, Unified: true}}}
	in := inputs(t, mac, 200*gb)
	p := NewPlan(in, Choices{Mode: ModeDocker, Features: []string{"pictures.sd15"}})
	b := problem(p.Blockers, "docker-mac")
	if b == nil || !strings.Contains(b.Text.ES, "GPU de Apple") || !strings.Contains(b.Text.EN, "Apple GPU") {
		t.Fatalf("Docker on a Mac: %+v", p.Blockers)
	}
	if p.Confirmable() {
		t.Error("Docker mode on a Mac must not be confirmable")
	}
	if problem(NewPlan(in, Choices{Mode: ModeNative, Features: []string{"pictures.sd15"}}).Blockers, "docker-mac") != nil {
		t.Error("the native install on a Mac has no Docker problem")
	}
	if problem(NewPlan(inputs(t, nvidia8GB, 200*gb), Choices{Mode: ModeDocker, Features: []string{"pictures.sd15"}}).Blockers, "docker-mac") != nil {
		t.Error("Docker on Linux is not refused for being a Mac")
	}
}

func TestBuildYourselfDownloadsNoEngineAndListsTheCommands(t *testing.T) {
	p := NewPlan(inputs(t, nvidia8GB, 200*gb), Choices{Build: true, Features: []string{"pictures.sd15", "lyrics.whisper", "music.heartmula-3b"}})
	for _, it := range p.Items {
		if it.Kind != "model" {
			t.Errorf("a build-yourself install downloads no program: %+v", it)
		}
	}
	for _, want := range []string{"scripts/build-sd.sh", "scripts/get-whisper.sh", "scripts/get-services.sh"} {
		if !slices.ContainsFunc(p.Commands, func(c string) bool { return strings.Contains(c, want) }) {
			t.Errorf("the commands lack %s: %v", want, p.Commands)
		}
	}
}

func TestUnknownFeatureBlocks(t *testing.T) {
	p := NewPlan(inputs(t, noGPU, 100*gb), Choices{Features: []string{"pictures.nonsense"}})
	if problem(p.Blockers, "unknown-feature") == nil {
		t.Errorf("blockers: %+v", p.Blockers)
	}
}

func TestPlanIsPure(t *testing.T) {
	in := inputs(t, nvidia8GB, 100*gb)
	c := Choices{Features: []string{"pictures.sd15", "music.acestep"}}
	a, b := NewPlan(in, c), NewPlan(in, c)
	if len(a.Items) != len(b.Items) || a.NeededBytes != b.NeededBytes {
		t.Error("the same inputs must give the same plan")
	}
	for i := range a.Items {
		if a.Items[i].ID != b.Items[i].ID {
			t.Errorf("the order of the items changed: %s / %s", a.Items[i].ID, b.Items[i].ID)
		}
	}
}

// the mapping between the capability table and the manifest has no gap
func TestFeatureComponentsCoverTheTableAndTheManifest(t *testing.T) {
	tb, m := table(t), manifest(t, 1)
	inManifest := map[string]bool{}
	for _, e := range m.Components {
		inManifest[e.ID] = true
	}
	used := map[string]bool{}
	for _, r := range tb {
		comps, ok := featureComponents[r.ID]
		if !ok {
			t.Errorf("row %s has no entry in featureComponents", r.ID)
		}
		for _, c := range comps {
			used[c] = true
			if !inManifest[c] {
				t.Errorf("row %s names component %q, which the manifest does not have", r.ID, c)
			}
		}
	}
	for id := range featureComponents {
		found := false
		for _, r := range tb {
			found = found || r.ID == id
		}
		if !found {
			t.Errorf("featureComponents names %q, which is not a row of the table", id)
		}
	}
	for _, c := range baseComponents {
		used[c] = true
	}
	// lionclap is the sound-tag recogniser of the assistant: no row of the table, installed with the music services later
	for id := range inManifest {
		if !used[id] && id != "lionclap" && id != "yt-dlp" {
			t.Errorf("component %q of the manifest is reached by no feature", id)
		}
	}
}

// catalogModels is the model catalog of the program as the setup reads it (cmd/veritmo/setup.go does the same conversion).
// It reads the catalog file itself: the server imports this package (the dashboard's uninstall), so a test of this package cannot import the server.
func catalogModels() []Model {
	raw, err := os.ReadFile("../server/catalog.json")
	if err != nil {
		panic(err)
	}
	var entries []modelcat.Entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		panic(err)
	}
	var out []Model
	for i := range entries {
		entries[i].FillLicence()
		e := entries[i]
		m := Model{ID: e.ID, Name: e.Name, SizeBytes: e.SizeBytes, Licence: e.Licence, RequiresToken: e.RequiresToken}
		for _, f := range e.Files {
			m.Files = append(m.Files, ModelFile{Name: f.Name, URL: f.URL, Convert: f.Convert})
		}
		out = append(out, m)
	}
	return out
}

func TestBuildCommandsAreAdaptedToTheSystemAndItsBackend(t *testing.T) {
	nvidiaWindows := nvidia8GB
	nvidiaWindows.OS = "windows"
	apple := machine.Machine{OS: "darwin", Arch: "arm64", RAMMB: 16384, Cores: 10,
		GPUs: []machine.GPU{{Vendor: machine.VendorApple, Name: "Apple M4", VRAMMB: ip(16384), Backend: machine.BackendMetal}}}
	feats := []string{"pictures.sd15", "lyrics.whisper"}
	cases := []struct {
		name    string
		m       machine.Machine
		want    []string
		not     []string
		note    string
		noteNot string
	}{
		{"Windows with Vulkan goes through with-msvc.sh, in Git Bash", amdWindows,
			[]string{"BACKEND=vulkan bash scripts/with-msvc.sh bash scripts/build-sd.sh", "bash scripts/get-whisper.sh --build"}, []string{"BACKEND=cuda"}, "Git Bash", "CUDA_ARCHS"},
		{"Windows with CUDA names the backend and needs no with-msvc.sh", nvidiaWindows,
			[]string{"BACKEND=cuda bash scripts/build-sd.sh"}, []string{"with-msvc"}, "Git Bash", ""},
		{"macOS builds with Metal, not with the CUDA the scripts default to", apple,
			[]string{"BACKEND=metal bash scripts/build-sd.sh"}, []string{"BACKEND=cuda", "with-msvc"}, "terminal", "Git Bash"},
		{"Linux without a card builds for the CPU", noGPU,
			[]string{"BACKEND=cpu bash scripts/build-sd.sh"}, []string{"BACKEND=cuda"}, "terminal", "Git Bash"},
	}
	for _, c := range cases {
		p := NewPlan(inputs(t, c.m, 200*gb), Choices{Build: true, Features: feats})
		joined := strings.Join(p.Commands, "\n")
		for _, w := range c.want {
			if !strings.Contains(joined, w) {
				t.Errorf("%s: lacks %q in:\n%s", c.name, w, joined)
			}
		}
		for _, n := range c.not {
			if strings.Contains(joined, n) {
				t.Errorf("%s: must not hold %q in:\n%s", c.name, n, joined)
			}
		}
		if !strings.Contains(p.CommandsNote.EN, c.note) || !strings.Contains(p.CommandsNote.ES, c.note) && c.note == "Git Bash" {
			t.Errorf("%s: the note must say where to run them (%q): %+v", c.name, c.note, p.CommandsNote)
		}
		if c.noteNot != "" && strings.Contains(p.CommandsNote.EN, c.noteNot) {
			t.Errorf("%s: the note must not mention %q: %+v", c.name, c.noteNot, p.CommandsNote)
		}
		if p.CommandsNote.ES == "" || p.CommandsNote.EN == "" {
			t.Errorf("%s: the note has both languages", c.name)
		}
	}
	// what is not built does not get a note: no build, no commands
	if p := NewPlan(inputs(t, amdWindows, 200*gb), Choices{Features: feats}); len(p.Commands) != 0 || p.CommandsNote.EN != "" {
		t.Errorf("without Build there are no commands: %+v %+v", p.Commands, p.CommandsNote)
	}
}

// The essential package is the features with which Veritmo works; the rest is optional.
func TestTheEssentialPackageIsMarkedInThePlan(t *testing.T) {
	var got []string
	for _, f := range NewPlan(inputs(t, nvidia8GB, 200*gb), Choices{}).Features {
		if f.Essential {
			got = append(got, f.ID)
		}
	}
	slices.Sort(got)
	want := []string{"lyrics.whisper", "music.acestep", "pictures.age-check", "pictures.sd15", "video.animatediff-v3"}
	if !slices.Equal(got, want) {
		t.Errorf("essential features: %v, want %v", got, want)
	}
}

func TestACardThatDoesNotHaveTheFullMusicPackageGetsTheSmallerOne(t *testing.T) {
	in := inputs(t, nvidia8GB, 200*gb)
	in.Catalog = catalogModels()
	p := NewPlan(in, Choices{Mode: ModeNative, Dir: "/d", Features: []string{"music.acestep"}})
	var f Feature
	for _, x := range p.Features {
		if x.ID == "music.acestep" {
			f = x
		}
	}
	if f.Verdict != capability.Tight || !f.Essential {
		t.Fatalf("a card of 8 GB fits the package of 8 GB: %+v", f)
	}
	if it := item(p, "music-acestep-8gb"); it == nil {
		t.Errorf("the package of 8 GB is what is installed: %v", p.Items)
	}
	if it := item(p, "music-acestep-1-7b-turbo"); it != nil {
		t.Errorf("the full package is not: %+v", it)
	}
}

// MiniMax H3 is installed only with its licence accepted, and the plan shows all of what is accepted: the licence and its version, where it applies, its
// acceptable-use policy and how to ask for a licence in the excluded places. It is never one of the features the page preselects.
func TestMiniMaxH3NeedsItsWholeLicenceAccepted(t *testing.T) {
	in := inputs(t, nvidia8GB, 200*gb)
	p := NewPlan(in, Choices{Features: []string{"video.minimax-h3-q4"}})
	if problem(p.Blockers, "licence-not-accepted") == nil || p.Confirmable() {
		t.Fatalf("without the acceptance: %+v", p.Blockers)
	}
	var note *LicenceNote
	for i := range p.Licences {
		if p.Licences[i].ID == "minimax-h3-community" {
			note = &p.Licences[i]
		}
	}
	if note == nil || note.Accepted || note.Version != "2026-08-02" || !strings.Contains(note.Territory, "European Union") || note.Policy == "" || note.Request == "" {
		t.Fatalf("the plan lists the licence with its territory, policy and how to ask for one: %+v", p.Licences)
	}
	for _, f := range p.Features {
		if f.ID == "video.minimax-h3-q4" && (!f.NeedsAcceptance || f.Licence == nil || f.Licence.ID != "minimax-h3-community") {
			t.Errorf("the feature says it needs the acceptance: %+v", f)
		}
	}
	p = NewPlan(in, Choices{Features: []string{"video.minimax-h3-q4"}, Accepted: []string{"minimax-h3-community"}})
	if problem(p.Blockers, "licence-not-accepted") != nil {
		t.Errorf("accepted: %+v", p.Blockers)
	}
}

// The written gestures need two models, each under its own licence: both are downloaded and both are asked.
func TestWrittenGesturesNeedBothModelsAndBothLicences(t *testing.T) {
	in := inputs(t, nvidia8GB, 200*gb)
	p := NewPlan(in, Choices{Features: []string{"motion.gestures"}, Accepted: []string{"nvidia-open-model"}})
	if p.Confirmable() || problem(p.Blockers, "licence-not-accepted") == nil {
		t.Fatalf("with only one of the two: %+v", p.Blockers)
	}
	p = NewPlan(in, Choices{Features: []string{"motion.gestures"}, Accepted: []string{"nvidia-open-model", "llama3-community"}})
	if !p.Confirmable() {
		t.Fatalf("with both: %+v", p.Blockers)
	}
	for _, id := range []string{"kimodo", "gesture-kimodo-soma", "gesture-kimodo-encoder"} {
		if item(p, id) == nil {
			t.Errorf("%s is not in the plan: %+v", id, p.Items)
		}
	}
	listed := map[string]bool{}
	for _, l := range p.Licences {
		listed[l.ID] = l.Accepted
	}
	if !listed["nvidia-open-model"] || !listed["llama3-community"] {
		t.Errorf("both licences are listed as accepted: %+v", p.Licences)
	}
}

// "Lyrics: Whisper" is in the essentials: it installs the program and its model (574 MB), and the page shows both with their weight. The row of the table
// used to name no model, so only the program came and the lyrics failed at the first song.
func TestWhisperComesWithItsModelAndItsWeight(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	s, h := newTestServer(t, f)
	var p Plan
	decode(t, call(h, s, "POST", "/setup/api/plan", Choices{Mode: ModeNative, Dir: f.dir, Features: []string{"lyrics.whisper"}}), &p)
	m := item(p, "transcription-whisper-large-v3-turbo")
	if m == nil || m.Kind != "model" || m.Size != 574041195 || m.Dest != "models" {
		t.Fatalf("the model of Whisper is not in the plan: %+v", m)
	}
	var feat *Feature
	for i := range p.Features {
		if p.Features[i].ID == "lyrics.whisper" {
			feat = &p.Features[i]
		}
	}
	if feat == nil || feat.SizeBytes != 574041195 {
		t.Errorf("the feature does not say what it weighs: %+v", feat)
	}
}
