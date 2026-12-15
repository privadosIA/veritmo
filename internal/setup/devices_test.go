package setup

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/platform/machine"
)

func optionIDs(os []DeviceOption) []string {
	var out []string
	for _, o := range os {
		out = append(out, o.ID)
	}
	return out
}

func optionByID(os []DeviceOption, id string) DeviceOption {
	for _, o := range os {
		if o.ID == id {
			return o
		}
	}
	return DeviceOption{}
}

func TestDeviceOptionsOfAServerWithAnNvidiaCardAndALoader(t *testing.T) {
	got := DeviceOptions(nvidiaVulkan())
	if want := []string{"auto", "gpu:0/cuda", "gpu:0/vulkan", "cpu"}; !slices.Equal(optionIDs(got), want) {
		t.Fatalf("%v, want %v", optionIDs(got), want)
	}
	if got[0].Device != "auto" || got[0].Backend != "" || !strings.Contains(got[0].Label.EN, "CUDA") || !strings.Contains(got[0].Label.ES, "Automático") {
		t.Errorf("automatic says what it is: %+v", got[0])
	}
	v := optionByID(got, "gpu:0/vulkan")
	if !v.Experimental || v.Device != "gpu:0" || v.Backend != "vulkan" || !strings.Contains(v.Label.EN, "8 GB") || !strings.Contains(v.Label.ES, "Vulkan") {
		t.Errorf("Vulkan is experimental and the card and its memory are said: %+v", v)
	}
	if o := optionByID(got, "gpu:0/cuda"); o.Experimental {
		t.Errorf("CUDA on NVIDIA is not experimental: %+v", o)
	}
	if o := optionByID(got, "cpu"); o.Device != "cpu" || o.Label.ES != "Solo la CPU" || o.Label.EN != "CPU only" {
		t.Errorf("CPU only: %+v", o)
	}
}

func TestDeviceOptionsOtherMachines(t *testing.T) {
	// no card: only automatic, which says it is the CPU
	got := DeviceOptions(noGPU)
	if len(got) != 1 || got[0].ID != "auto" || !strings.Contains(got[0].Label.EN, "CPU") {
		t.Errorf("no card: %+v", got)
	}
	// an NVIDIA card with no Vulkan loader cannot be offered Vulkan
	if ids := optionIDs(DeviceOptions(nvidia8GB)); slices.Contains(ids, "gpu:0/vulkan") {
		t.Errorf("no loader, no Vulkan: %v", ids)
	}
	// an AMD card has Vulkan as its own backend, and it is not listed twice
	if ids := optionIDs(DeviceOptions(amdWindows)); !slices.Equal(ids, []string{"auto", "gpu:0/vulkan", "cpu"}) {
		t.Errorf("AMD: %v", ids)
	}
	// an Apple card has Metal and nothing else, even with a loader
	apple := machine.Machine{OS: "darwin", Arch: "arm64", RAMMB: 16384, Vulkan: true,
		GPUs: []machine.GPU{{Vendor: machine.VendorApple, Name: "Apple M4", VRAMMB: ip(12288), Backend: machine.BackendMetal}}}
	if ids := optionIDs(DeviceOptions(apple)); !slices.Equal(ids, []string{"auto", "gpu:0/metal", "cpu"}) {
		t.Errorf("Apple: %v", ids)
	}
	// two cards: each one is listed, so that the second can be chosen
	two := nvidiaVulkan()
	two.GPUs = append(two.GPUs, two.GPUs[0])
	if ids := optionIDs(DeviceOptions(two)); !slices.Contains(ids, "gpu:1/cuda") || !slices.Contains(ids, "gpu:1/vulkan") {
		t.Errorf("two cards: %v", ids)
	}
}

func TestEveryOptionOfTheListIsAChoiceTheMachineAccepts(t *testing.T) {
	for _, m := range []machine.Machine{noGPU, nvidia8GB, nvidiaVulkan(), amdWindows} {
		for _, o := range DeviceOptions(m) {
			if err := ValidateChoice(m, o.Device, o.Backend); err != nil {
				t.Errorf("%s on %+v: %v", o.ID, m.GPUs, err)
			}
			p := NewPlan(inputs(t, m, 500*gb), Choices{Device: o.Device, Backend: o.Backend, Features: []string{"pictures.sd15"}})
			if hasBlocker(p, "bad-device") || hasBlocker(p, "bad-backend") {
				t.Errorf("%s: the plan refuses what it offered: %+v", o.ID, p.Blockers)
			}
		}
	}
}

func TestMachineAnswerCarriesTheDevicesAndPlanAndInstallRefuseWhatIsNotOneOfThem(t *testing.T) {
	f := &fakeEnv{mach: nvidiaVulkan()}
	s, h := newTestServer(t, f)
	var a MachineAnswer
	decode(t, call(h, s, "GET", "/setup/api/machine", nil), &a)
	if !slices.Equal(optionIDs(a.Devices), []string{"auto", "gpu:0/cuda", "gpu:0/vulkan", "cpu"}) {
		t.Errorf("devices: %v", optionIDs(a.Devices))
	}
	for name, c := range map[string]Choices{
		"a card that is not there":      {Mode: ModeNative, Dir: f.dir, Device: "gpu:1", Features: []string{"pictures.sd15"}},
		"a backend the card cannot use": {Mode: ModeNative, Dir: f.dir, Device: "gpu:0", Backend: "metal", Features: []string{"pictures.sd15"}},
		"a backend with the CPU":        {Mode: ModeNative, Dir: f.dir, Device: "cpu", Backend: "vulkan", Features: []string{"pictures.sd15"}},
	} {
		for _, path := range []string{"/setup/api/plan", "/setup/api/install"} {
			w := call(h, s, "POST", path, c)
			if w.Code != http.StatusBadRequest {
				t.Errorf("%s %s: %d, want 400", name, path, w.Code)
			}
		}
	}
	if w := call(h, s, "POST", "/setup/api/plan", Choices{Device: "gpu:1"}); !strings.Contains(w.Body.String(), "one graphic card") {
		t.Errorf("it says what the machine has: %s", w.Body)
	}
	if _, err := os.Stat(f.dir); err == nil {
		t.Error("a refused choice writes nothing")
	}
	if f.ran.Load() != 0 {
		t.Error("a refused choice installs nothing")
	}
}

// ---- the record (3.2)

func installWith(t *testing.T, dir string, device, prefer string, items ...Item) {
	t.Helper()
	p := planOf(dir, items...)
	p.Device, p.Prefer = device, prefer
	if err := Run(context.Background(), p, Options{}); err != nil {
		t.Fatal(err)
	}
}

func deviceArchive(t *testing.T, s *fileServer, id, variant string) Item {
	t.Helper()
	arc := tarGz(t, entry{id, "#!/bin/sh\necho " + variant + "\n", 0o755})
	s.set("/"+id+"-"+variant+".tar.gz", arc)
	return Item{Kind: "archive", ID: id, Variant: variant, URL: s.URL + "/" + id + "-" + variant + ".tar.gz", SHA256: sum256(arc), Size: int64(len(arc)), Dest: "bin"}
}

func TestTheRecordHoldsTheDeviceTheInstallWasMadeFor(t *testing.T) {
	s := newServer(t)
	for _, c := range []struct{ device, prefer, wantDevice, wantBackend string }{
		{"cpu", "", "cpu", ""},
		{"gpu:0", "vulkan", "gpu:0", "vulkan"},
		{"auto", "", "", ""}, // automatic is not written down
	} {
		dir := t.TempDir()
		installWith(t, dir, c.device, c.prefer, deviceArchive(t, s, "whisper-cli", "cpu"))
		rec, ok := LoadRecord(dir)
		if !ok || rec.Device != c.wantDevice || rec.Backend != c.wantBackend {
			t.Errorf("%+v: the record says %q %q", c, rec.Device, rec.Backend)
		}
	}
}

func TestARecordFromBeforeTheChoiceIsReadAsAutomatic(t *testing.T) {
	dir := t.TempDir()
	old := `{"version": 1, "items": {"archive/sd/cuda": {"files": [{"path": "bin/sd", "size": 3}], "at": "2026-12-01T10:00:00Z"}}}`
	if err := os.WriteFile(filepath.Join(dir, RecordFile), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	rd := RecordedDeviceOf(dir)
	if rd == nil || rd.Device != "" || rd.Backend != "" || !rd.Locked {
		t.Errorf("an old record is automatic, and locked because it has an engine: %+v", rd)
	}
	if m := ReadManage(context.Background(), dir); m.Device == nil || m.Device.Device != "" || !m.Device.Locked {
		t.Errorf("the management screen reads it: %+v", m.Device)
	}
	if RecordedDeviceOf(t.TempDir()) != nil {
		t.Error("a folder with no record has no device")
	}
}

func TestEnginesAlreadyInstalledLockTheDeviceOfTheFolder(t *testing.T) {
	s := newServer(t)
	dir := t.TempDir()
	installWith(t, dir, "cpu", "", deviceArchive(t, s, "sd", "cpu"))
	if rd := RecordedDeviceOf(dir); rd == nil || rd.Device != "cpu" || !rd.Locked {
		t.Fatalf("%+v", rd)
	}

	f := &fakeEnv{mach: nvidiaVulkan(), dir: dir}
	srv, h := newTestServer(t, f)
	// the page asks for automatic (the CUDA card), the folder was made for the CPU: the plan is the folder's
	var p Plan
	decode(t, call(h, srv, "POST", "/setup/api/plan", Choices{Mode: ModeNative, Dir: dir, Device: "auto", Features: []string{"pictures.sd15"}}), &p)
	if p.Device != "cpu" || variantOfItem(p, "sd") != "cpu" || !p.DeviceLocked {
		t.Errorf("the plan follows the record and says it is locked: %q %q %v", p.Device, variantOfItem(p, "sd"), p.DeviceLocked)
	}
	// and the machine answer and the management state say it, for the page to show it locked
	var a MachineAnswer
	decode(t, call(h, srv, "GET", "/setup/api/machine?dir="+dir, nil), &a)
	if a.Recorded == nil || a.Recorded.Device != "cpu" || !a.Recorded.Locked {
		t.Errorf("recorded device: %+v", a.Recorded)
	}
	// a folder with no engines is free to choose
	free := &fakeEnv{mach: nvidiaVulkan(), dir: t.TempDir()}
	srv2, h2 := newTestServer(t, free)
	var fresh Plan // a new value: a field that is false is left out of the JSON, and would keep what the first answer put in p
	decode(t, call(h2, srv2, "POST", "/setup/api/plan", Choices{Mode: ModeNative, Dir: free.dir, Device: "cpu", Features: []string{"pictures.sd15"}}), &fresh)
	if fresh.Device != "cpu" || fresh.DeviceLocked {
		t.Errorf("a new folder takes the choice and is not locked: %q %v", fresh.Device, fresh.DeviceLocked)
	}
}
