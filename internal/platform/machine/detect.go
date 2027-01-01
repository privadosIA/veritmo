package machine

import (
	"context"
	"path"
	"slices"
	"strconv"
	"strings"

	"veritmo/internal/platform/cgroup"
)

func detectLinux(ctx context.Context, e env, m *Machine) {
	if b, err := e.FS.ReadFile("/proc/meminfo"); err == nil {
		if mb, ok := meminfoMB(b); ok {
			m.RAMMB = mb
		}
	}
	if m.RAMMB == 0 {
		m.note("RAM could not be read from /proc/meminfo")
	}
	// a container (a Proxmox LXC, Docker) or a service with MemoryMax has less than the machine says: that is the RAM Veritmo has to work with
	if b, err := e.FS.ReadFile("/proc/self/cgroup"); err == nil {
		if l, ok := cgroup.MemoryLimit(string(b), e.FS.ReadFile); ok {
			if mb := int(l.Bytes >> 20); mb > 0 && (m.RAMMB == 0 || mb < m.RAMMB) {
				m.RAMMB = mb
			}
		}
	}
	if b, err := e.FS.ReadFile("/proc/cpuinfo"); err == nil {
		model, n := cpuinfo(b)
		m.CPUModel = model
		if n > 0 {
			m.Cores = n
		}
	}
	if m.CPUModel == "" {
		m.note("the CPU model could not be read from /proc/cpuinfo")
	}

	nvidia := nvidiaGPUs(ctx, e)
	m.GPUs = append(m.GPUs, nvidia...)

	cards, _ := e.FS.ReadDir("/sys/class/drm")
	for _, c := range cards {
		if !drmCard.MatchString(c) {
			continue
		}
		dev := path.Join("/sys/class/drm", c, "device")
		v, err := e.FS.ReadFile(path.Join(dev, "vendor"))
		if err != nil || !deviceReached(e, dev) {
			continue
		}
		vendor := pciVendor(strings.TrimSpace(string(v)))
		if vendor == "" {
			continue
		}
		if vendor == VendorNVIDIA {
			if len(nvidia) == 0 {
				m.GPUs = append(m.GPUs, newGPU(VendorNVIDIA, "NVIDIA card", nil))
				m.note("an NVIDIA card is present but nvidia-smi gave nothing: is the driver installed?")
			}
			continue
		}
		driver := ""
		if u, err := e.FS.ReadFile(path.Join(dev, "uevent")); err == nil {
			driver = drmDriver(u)
		}
		name := strings.ToUpper(vendor[:1]) + vendor[1:] + " GPU"
		if vendor == VendorAMD {
			name = "AMD GPU"
		}
		if driver != "" {
			name += " (" + driver + ")"
		}
		var mem *int
		if b, err := e.FS.ReadFile(path.Join(dev, "mem_info_vram_total")); err == nil {
			if bytes, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64); err == nil {
				mem = intp(int(bytes >> 20))
			}
		}
		if mem == nil {
			m.note(name + ": its memory could not be read (an integrated card shares the system's RAM)")
		}
		m.GPUs = append(m.GPUs, newGPU(vendor, name, mem))
	}
}

// deviceReached says whether the card's render node is in /dev/dri: a container sees in /sys every card of the host, also the ones that were not
// passed to it, and it can only use a card whose node it has. A card whose node /sys does not name is taken as there.
func deviceReached(e env, dev string) bool {
	names, err := e.FS.ReadDir(path.Join(dev, "drm"))
	if err != nil {
		return true
	}
	for _, node := range names {
		if !strings.HasPrefix(node, "renderD") {
			continue
		}
		have, _ := e.FS.ReadDir("/dev/dri")
		return slices.Contains(have, node)
	}
	return true
}

func nvidiaGPUs(ctx context.Context, e env) []GPU {
	if e.Run == nil {
		return nil
	}
	// with the compute capability when the driver knows the field (the engines are built for some architectures); without it otherwise
	if out, err := e.Run.Run(ctx, "nvidia-smi", []string{"--query-gpu=name,memory.total,driver_version,compute_cap", "--format=csv,noheader,nounits"}); err == nil {
		if gpus := nvidiaSMICap(out); len(gpus) > 0 {
			return gpus
		}
	}
	out, err := e.Run.Run(ctx, "nvidia-smi", []string{"--query-gpu=name,memory.total,driver_version", "--format=csv,noheader,nounits"})
	if err != nil {
		return nil
	}
	return nvidiaSMI(out)
}

// displayClass is the registry key of the display adapters; each adapter is a numbered subkey (0000, 0001...).
const displayClass = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`

func detectWindows(ctx context.Context, e env, m *Machine) {
	if e.TotalRAM != nil {
		if b, err := e.TotalRAM(); err == nil {
			m.RAMMB = int(b >> 20)
		}
	}
	if m.RAMMB == 0 {
		m.note("RAM could not be read")
	}
	if e.Reg != nil {
		if s, ok := e.Reg.String(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString"); ok {
			m.CPUModel = strings.TrimSpace(s)
		}
	}
	if m.CPUModel == "" {
		m.note("the CPU model could not be read from the registry")
	}

	nvidia := nvidiaGPUs(ctx, e)
	m.GPUs = append(m.GPUs, nvidia...)
	if e.Reg == nil {
		return
	}
	subs, _ := e.Reg.SubKeys(displayClass)
	for _, sub := range subs {
		if _, err := strconv.Atoi(sub); err != nil || len(sub) != 4 {
			continue
		}
		key := displayClass + `\` + sub
		id, _ := e.Reg.String(key, "MatchingDeviceId")
		vendor := ""
		if i := strings.Index(strings.ToLower(id), "ven_"); i >= 0 && len(id) >= i+8 {
			vendor = pciVendor(id[i : i+8])
		}
		if vendor == "" || vendor == VendorNVIDIA {
			continue // virtual adapters, and NVIDIA through nvidia-smi
		}
		name, _ := e.Reg.String(key, "DriverDesc")
		if name == "" {
			name = vendor + " GPU"
		}
		// HardwareInformation.qwMemorySize holds the real size; Win32_VideoController.AdapterRAM is 32 bits and stops at 4 GB.
		var mem *int
		if n, ok := e.Reg.Uint(key, "HardwareInformation.qwMemorySize"); ok && n > 0 {
			mem = intp(int(n >> 20))
		} else {
			m.note(name + ": its memory could not be read from the registry")
		}
		g := newGPU(vendor, name, mem)
		g.Driver, _ = e.Reg.String(key, "DriverVersion") // as Windows keeps it, e.g. 31.0.21914.4003
		m.GPUs = append(m.GPUs, g)
	}
}

func detectDarwin(ctx context.Context, e env, m *Machine) {
	sysctl := func(key string) string {
		if e.Run == nil {
			return ""
		}
		out, err := e.Run.Run(ctx, "sysctl", []string{"-n", key})
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	if n, err := strconv.ParseUint(sysctl("hw.memsize"), 10, 64); err == nil {
		m.RAMMB = int(n >> 20)
	} else {
		m.note("RAM could not be read with sysctl hw.memsize")
	}
	m.CPUModel = sysctl("machdep.cpu.brand_string")
	if n, err := strconv.Atoi(sysctl("hw.ncpu")); err == nil {
		m.Cores = n
	}
	if m.CPUModel == "" {
		m.note("the CPU model could not be read with sysctl")
	}
	if sysctl("hw.optional.arm64") == "1" {
		g := newGPU(VendorApple, m.CPUModel, intp(int(float64(m.RAMMB)*appleGPUShare)))
		g.Unified = true
		m.GPUs = append(m.GPUs, g)
		return
	}
	m.note("an Intel Mac: no Metal backend is considered, so the card is not listed")
}
