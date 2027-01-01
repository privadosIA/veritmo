package machine

import (
	"context"
	"errors"
	"io/fs"
	"sort"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
)

// mapFS is a file system of recorded files: a directory exists when a file lives under it.
type mapFS map[string]string

func (f mapFS) ReadFile(name string) ([]byte, error) {
	if s, ok := f[name]; ok {
		return []byte(s), nil
	}
	return nil, fs.ErrNotExist
}

func (f mapFS) ReadDir(name string) ([]string, error) {
	seen := map[string]bool{}
	for p := range f {
		if rest, ok := strings.CutPrefix(p, name+"/"); ok {
			seen[strings.SplitN(rest, "/", 2)[0]] = true
		}
	}
	var out []string
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out, nil
}

// fakeRun answers commands from a table of "name args" → output; anything else fails, as a missing program does.
func fakeRun(answers map[string]string) runner.CommandRunner {
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(i runner.Invocation) runner.ScriptedResult {
		if out, ok := answers[strings.Join(append([]string{i.Name}, i.Args...), " ")]; ok {
			return runner.ScriptedResult{Stdout: []byte(out)}
		}
		return runner.ScriptedResult{Err: errors.New("executable file not found")}
	})
	return fr
}

type fakeReg struct {
	keys map[string]map[string]any // path → value name → string or uint64
}

func (r fakeReg) SubKeys(path string) ([]string, error) {
	var out []string
	for p := range r.keys {
		if rest, ok := strings.CutPrefix(p, path+`\`); ok {
			out = append(out, rest)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (r fakeReg) String(path, name string) (string, bool) {
	s, ok := r.keys[path][name].(string)
	return s, ok
}

func (r fakeReg) Uint(path, name string) (uint64, bool) {
	n, ok := r.keys[path][name].(uint64)
	return n, ok
}

const meminfo16 = "MemTotal:       32768000 kB\nMemFree:         1000 kB\n"

const sampleCPUInfo = "processor\t: 0\nmodel name\t: AMD Ryzen 7 5800X 8-Core Processor\n\nprocessor\t: 1\nmodel name\t: AMD Ryzen 7 5800X 8-Core Processor\n"

func TestLinuxAMDWith8GB(t *testing.T) {
	m := detect(context.Background(), env{OS: "linux", Arch: "amd64", Cores: 2, Run: fakeRun(nil), FS: mapFS{
		"/proc/meminfo": meminfo16, "/proc/cpuinfo": sampleCPUInfo,
		"/sys/class/drm/card0/device/vendor":              "0x1002\n",
		"/sys/class/drm/card0/device/uevent":              "DRIVER=amdgpu\nPCI_ID=1002:73DF\n",
		"/sys/class/drm/card0/device/mem_info_vram_total": "8589934592\n",
		"/sys/class/drm/card0-DP-1/status":                "connected\n",
	}})
	if m.RAMMB != 32000 || m.CPUModel != "AMD Ryzen 7 5800X 8-Core Processor" || m.Cores != 2 {
		t.Fatalf("system: %+v", m)
	}
	if len(m.GPUs) != 1 {
		t.Fatalf("gpus: %+v", m.GPUs)
	}
	g := m.GPUs[0]
	if g.Vendor != VendorAMD || g.VRAMMB == nil || *g.VRAMMB != 8192 || g.Backend != BackendVulkan || !g.Experimental {
		t.Fatalf("gpu: %+v", g)
	}
}

func TestLinuxNVIDIAComesFromNvidiaSMIOnly(t *testing.T) {
	m := detect(context.Background(), env{OS: "linux", Arch: "amd64", Run: fakeRun(map[string]string{
		"nvidia-smi --query-gpu=name,memory.total,driver_version --format=csv,noheader,nounits": "NVIDIA GeForce RTX 4070 Laptop GPU, 8188, 570.133.07\nNVIDIA GeForce RTX 5060 Ti, 16311, 570.133.07\n",
	}), FS: mapFS{
		"/proc/meminfo": meminfo16, "/proc/cpuinfo": sampleCPUInfo,
		"/sys/class/drm/card0/device/vendor": "0x10de\n",
		"/sys/class/drm/card1/device/vendor": "0x10de\n",
	}})
	if len(m.GPUs) != 2 || m.GPUs[0].Backend != BackendCUDA || *m.GPUs[0].VRAMMB != 8188 || *m.GPUs[1].VRAMMB != 16311 {
		t.Fatalf("gpus: %+v", m.GPUs)
	}
	if m.GPUs[0].Driver != "570.133.07" || m.GPUs[1].Driver != "570.133.07" {
		t.Errorf("the driver of each card: %q, %q", m.GPUs[0].Driver, m.GPUs[1].Driver)
	}
	if len(m.Notes) != 0 {
		t.Fatalf("notes: %v", m.Notes)
	}
}

func TestLinuxNVIDIACardWithoutDriverSaysSo(t *testing.T) {
	m := detect(context.Background(), env{OS: "linux", Run: fakeRun(nil), FS: mapFS{
		"/proc/meminfo": meminfo16, "/proc/cpuinfo": sampleCPUInfo, "/sys/class/drm/card0/device/vendor": "0x10de\n",
	}})
	if len(m.GPUs) != 1 || m.GPUs[0].VRAMMB != nil || len(m.Notes) == 0 {
		t.Fatalf("gpus %+v notes %v", m.GPUs, m.Notes)
	}
}

func TestLinuxWithoutGPU(t *testing.T) {
	m := detect(context.Background(), env{OS: "linux", Run: fakeRun(nil), FS: mapFS{
		"/proc/meminfo": meminfo16, "/proc/cpuinfo": sampleCPUInfo,
		"/sys/class/drm/card0/device/vendor": "0x1af4\n", // a virtio adapter of a virtual machine
	}})
	if m.GPUs == nil || len(m.GPUs) != 0 {
		t.Fatalf("want an empty, non-nil list, got %#v", m.GPUs)
	}
}

func TestLinuxUnreadableThingsAreNotesNotFailures(t *testing.T) {
	m := detect(context.Background(), env{OS: "linux", Run: fakeRun(nil), FS: mapFS{}})
	if m.RAMMB != 0 || m.CPUModel != "" || len(m.Notes) < 2 {
		t.Fatalf("%+v", m)
	}
}

func TestArmCPUInfoUsesHardwareLine(t *testing.T) {
	model, cores := cpuinfo([]byte("processor : 0\nprocessor : 1\nHardware : BCM2835\n"))
	if model != "BCM2835" || cores != 2 {
		t.Fatalf("%q %d", model, cores)
	}
}

const adapters = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`

func TestWindowsAMDWith16GBIsNotShownAs4(t *testing.T) {
	reg := fakeReg{keys: map[string]map[string]any{
		`HARDWARE\DESCRIPTION\System\CentralProcessor\0`: {"ProcessorNameString": "AMD Ryzen 9 7950X  "},
		adapters + `\0000`: {"MatchingDeviceId": `PCI\VEN_1002&DEV_744C&SUBSYS_0E391002`, "DriverDesc": "AMD Radeon RX 7900 GRE",
			"HardwareInformation.qwMemorySize": uint64(16 << 30), "DriverVersion": "32.0.21025.10016"},
		adapters + `\0001`:       {"MatchingDeviceId": `ROOT\BASICDISPLAY`, "DriverDesc": "Microsoft Basic Display Adapter"},
		adapters + `\Properties`: {},
	}}
	m := detect(context.Background(), env{OS: "windows", Run: fakeRun(nil), Reg: reg, TotalRAM: func() (uint64, error) { return 32 << 30, nil }})
	if m.RAMMB != 32768 || m.CPUModel != "AMD Ryzen 9 7950X" {
		t.Fatalf("system: %+v", m)
	}
	if len(m.GPUs) != 1 || *m.GPUs[0].VRAMMB != 16384 || m.GPUs[0].Backend != BackendVulkan || m.GPUs[0].Name != "AMD Radeon RX 7900 GRE" {
		t.Fatalf("gpus: %+v", m.GPUs)
	}
	if m.GPUs[0].Driver != "32.0.21025.10016" {
		t.Errorf("the driver comes from the registry: %q", m.GPUs[0].Driver)
	}
}

func TestWindowsAMDWithoutMemoryValueIsListedWithUnknownMemory(t *testing.T) {
	reg := fakeReg{keys: map[string]map[string]any{
		adapters + `\0000`: {"MatchingDeviceId": `PCI\VEN_1002&DEV_1638`, "DriverDesc": "AMD Radeon(TM) Graphics"},
	}}
	m := detect(context.Background(), env{OS: "windows", Run: fakeRun(nil), Reg: reg})
	if len(m.GPUs) != 1 || m.GPUs[0].VRAMMB != nil || len(m.Notes) == 0 {
		t.Fatalf("gpus %+v notes %v", m.GPUs, m.Notes)
	}
}

func TestWindowsNVIDIAFromNvidiaSMI(t *testing.T) {
	reg := fakeReg{keys: map[string]map[string]any{
		adapters + `\0000`: {"MatchingDeviceId": `PCI\VEN_10DE&DEV_2820`, "DriverDesc": "NVIDIA GeForce RTX 4070 Laptop GPU"},
	}}
	m := detect(context.Background(), env{OS: "windows", Reg: reg, Run: fakeRun(map[string]string{
		"nvidia-smi --query-gpu=name,memory.total,driver_version --format=csv,noheader,nounits": "NVIDIA GeForce RTX 4070 Laptop GPU, 8188, 572.16\r\n",
	})})
	if len(m.GPUs) != 1 || *m.GPUs[0].VRAMMB != 8188 {
		t.Fatalf("gpus: %+v", m.GPUs)
	}
}

func TestMacM4UnifiedMemory(t *testing.T) {
	m := detect(context.Background(), env{OS: "darwin", Arch: "arm64", Run: fakeRun(map[string]string{
		"sysctl -n hw.memsize": "17179869184\n", "sysctl -n machdep.cpu.brand_string": "Apple M4\n",
		"sysctl -n hw.ncpu": "10\n", "sysctl -n hw.optional.arm64": "1\n",
	})})
	if m.RAMMB != 16384 || m.CPUModel != "Apple M4" || m.Cores != 10 {
		t.Fatalf("system: %+v", m)
	}
	if len(m.GPUs) != 1 {
		t.Fatalf("gpus: %+v", m.GPUs)
	}
	g := m.GPUs[0]
	if g.Backend != BackendMetal || !g.Unified || *g.VRAMMB != 12288 || g.Experimental {
		t.Fatalf("gpu: %+v", g)
	}
}

func TestMacIntelHasNoGPUListed(t *testing.T) {
	m := detect(context.Background(), env{OS: "darwin", Run: fakeRun(map[string]string{
		"sysctl -n hw.memsize": "17179869184\n", "sysctl -n machdep.cpu.brand_string": "Intel(R) Core(TM) i7\n", "sysctl -n hw.optional.arm64": "0\n",
	})})
	if len(m.GPUs) != 0 || len(m.Notes) == 0 {
		t.Fatalf("%+v", m)
	}
}

func TestUnknownSystemStillAnswers(t *testing.T) {
	m := detect(context.Background(), env{OS: "plan9", Arch: "386"})
	if m.OS != "plan9" || len(m.Notes) != 1 || m.GPUs == nil {
		t.Fatalf("%+v", m)
	}
}

func TestDetectRunsHere(t *testing.T) {
	m := Detect(context.Background())
	if m.OS == "" || m.Arch == "" || m.GPUs == nil {
		t.Fatalf("%+v", m)
	}
}

func TestLinuxNVIDIAWithTwoDifferentCardsHasTheCapabilityOfEach(t *testing.T) {
	m := detect(context.Background(), env{OS: "linux", Arch: "amd64", Run: fakeRun(map[string]string{
		"nvidia-smi --query-gpu=name,memory.total,driver_version,compute_cap --format=csv,noheader,nounits": "NVIDIA GeForce RTX 4070, 12282, 576.02, 8.9\nNVIDIA GeForce RTX 5060, 8151, 576.02, 12.0\n",
	}), FS: mapFS{
		"/proc/meminfo": meminfo16, "/proc/cpuinfo": sampleCPUInfo,
		"/sys/class/drm/card0/device/vendor": "0x10de\n", "/sys/class/drm/card1/device/vendor": "0x10de\n",
	}})
	if len(m.GPUs) != 2 || m.GPUs[0].ComputeCap != "8.9" || m.GPUs[1].ComputeCap != "12.0" || *m.GPUs[1].VRAMMB != 8151 {
		t.Fatalf("gpus: %+v", m.GPUs)
	}
}

func TestAnOldDriverWithoutTheCapabilityFieldStillGivesTheCards(t *testing.T) {
	// the first query is refused (fakeRun has no answer for it) and the second one works, as in TestLinuxNVIDIAComesFromNvidiaSMIOnly
	m := detect(context.Background(), env{OS: "linux", Arch: "amd64", Run: fakeRun(map[string]string{
		"nvidia-smi --query-gpu=name,memory.total,driver_version --format=csv,noheader,nounits": "NVIDIA GeForce GTX 1060, 6144, 470.239.06\n",
	}), FS: mapFS{"/proc/meminfo": meminfo16, "/proc/cpuinfo": sampleCPUInfo, "/sys/class/drm/card0/device/vendor": "0x10de\n"}})
	if len(m.GPUs) != 1 || m.GPUs[0].ComputeCap != "" || *m.GPUs[0].VRAMMB != 6144 {
		t.Fatalf("gpus: %+v", m.GPUs)
	}
}

// an LXC of 32 GB on a host of 64: the container's /proc/meminfo may still say 64 (without lxcfs), and the limit is on the root its cgroup namespace shows
func TestLinuxRAMIsTheLimitOfTheContainerWhenItIsSmallerThanTheMachines(t *testing.T) {
	files := func(extra mapFS) mapFS {
		f := mapFS{"/proc/meminfo": "MemTotal:       67108864 kB\n", "/proc/cpuinfo": "model name\t: A CPU\n"}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}
	for name, c := range map[string]struct {
		fs   mapFS
		want int
	}{
		"no cgroup at all":                {files(nil), 65536},
		"a cgroup with no limit":          {files(mapFS{"/proc/self/cgroup": "0::/user.slice\n", "/sys/fs/cgroup/user.slice/memory.max": "max\n"}), 65536},
		"the container, 32 GB":            {files(mapFS{"/proc/self/cgroup": "0::/\n", "/sys/fs/cgroup/memory.max": "34359738368\n"}), 32768},
		"the service under the container": {files(mapFS{"/proc/self/cgroup": "0::/system.slice/veritmo.service\n", "/sys/fs/cgroup/memory.max": "34359738368\n"}), 32768},
		"a limit above the RAM":           {files(mapFS{"/proc/self/cgroup": "0::/\n", "/sys/fs/cgroup/memory.max": "137438953472\n"}), 65536},
	} {
		m := detect(context.Background(), env{OS: "linux", Arch: "amd64", Run: fakeRun(nil), FS: c.fs})
		if m.RAMMB != c.want {
			t.Errorf("%s: RAM %d MB, want %d", name, m.RAMMB, c.want)
		}
	}
}

// In a container /sys shows the cards of the host: one whose render node was not passed is not there.
func TestACardWithoutItsRenderNodeIsNotListed(t *testing.T) {
	files := map[string]string{
		"/proc/meminfo": meminfo16, "/proc/cpuinfo": sampleCPUInfo,
		"/sys/class/drm/card0/device/vendor":             "0x8086\n",
		"/sys/class/drm/card0/device/drm/renderD128/dev": "226:128\n",
		"/sys/class/drm/card1/device/vendor":             "0x1002\n",
		"/sys/class/drm/card1/device/drm/renderD129/dev": "226:129\n",
		"/dev/dri/renderD129":                            "",
	}
	m := detect(context.Background(), env{OS: "linux", Arch: "amd64", Run: fakeRun(nil), FS: mapFS(files)})
	if len(m.GPUs) != 1 || m.GPUs[0].Vendor != VendorAMD {
		t.Errorf("GPUs = %+v", m.GPUs)
	}
}
