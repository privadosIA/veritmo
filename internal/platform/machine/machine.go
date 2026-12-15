// Package machine reads what the computer is: system, RAM, CPU and graphic cards, on Linux, Windows and macOS, using only
// what the system and the vendor's driver already provide. Detection never fails as a whole: what cannot be read is left
// empty and a note says so.
//
// The reading of each source (a file of /proc, the output of nvidia-smi, a registry value) is a function of its text, so
// it is tested with recorded samples on any system; only the construction of the real sources is split by build tags.
package machine

import (
	"context"
	"runtime"
	"time"

	"veritmo/internal/platform/runner"
)

// The backend each card would be used with, and the vendors Detect knows.
const (
	BackendCUDA   = "cuda"
	BackendVulkan = "vulkan"
	BackendMetal  = "metal"

	VendorNVIDIA = "nvidia"
	VendorAMD    = "amd"
	VendorIntel  = "intel"
	VendorApple  = "apple"
)

// appleGPUShare is the part of the unified memory an Apple GPU can use, taken as 75 % (an estimate, to confirm on the M4).
const appleGPUShare = 0.75

// GPU is one graphic card.
type GPU struct {
	Vendor string `json:"vendor"`
	Name   string `json:"name"`
	// VRAMMB is the memory the card can use for a model; nil when it could not be read.
	VRAMMB *int `json:"vram_mb"`
	// Unified marks memory shared with the system (Apple Silicon): VRAMMB is then the part the GPU can take.
	Unified bool `json:"unified_memory,omitempty"`
	// Driver is the version of the driver, as the system reports it (nvidia-smi on NVIDIA; the registry on Windows); empty when it cannot be read.
	Driver string `json:"driver_version,omitempty"`
	// ComputeCap is the compute capability of an NVIDIA card ("8.9" for an RTX 4070, "12.0" for an RTX 5060), as nvidia-smi says it; empty when the driver does not.
	// The CUDA engines are built for some architectures, and a card older than all of them cannot run them.
	ComputeCap string `json:"compute_cap,omitempty"`
	// Backend is the one Veritmo would use with the card: NVIDIA cuda, AMD and Intel vulkan, Apple metal.
	Backend      string `json:"backend"`
	Experimental bool   `json:"experimental,omitempty"`
}

// Machine is what Detect found.
type Machine struct {
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	RAMMB    int    `json:"ram_mb"`
	CPUModel string `json:"cpu_model"`
	Cores    int    `json:"cores"`
	GPUs     []GPU  `json:"gpus"`
	// Vulkan says whether the system has a Vulkan loader (libvulkan, vulkan-1.dll).
	Vulkan bool     `json:"vulkan"`
	Notes  []string `json:"notes,omitempty"`
}

func (m *Machine) note(s string) { m.Notes = append(m.Notes, s) }

// fsReader is the part of the file system the readers use.
type fsReader interface {
	ReadFile(name string) ([]byte, error)
	// ReadDir lists the names in a directory.
	ReadDir(name string) ([]string, error)
}

// registry is the part of the Windows registry (HKEY_LOCAL_MACHINE) the readers use.
type registryReader interface {
	SubKeys(path string) ([]string, error)
	String(path, name string) (string, bool)
	// Uint reads a REG_DWORD, a REG_QWORD or an 8-byte REG_BINARY (a card's memory is stored as any of them).
	Uint(path, name string) (uint64, bool)
}

// env is everything Detect reads from; the real one is built per system (see source_*.go), tests build their own.
type env struct {
	OS, Arch string
	Cores    int
	FS       fsReader
	Run      runner.CommandRunner
	Reg      registryReader
	// TotalRAM is the system's RAM in bytes where the system has a call for it (Windows).
	TotalRAM func() (uint64, error)
	// HasVulkan says whether a Vulkan loader is installed.
	HasVulkan func() bool
}

// Detect reads the machine this program runs on.
func Detect(ctx context.Context) Machine { return detect(ctx, osEnv()) }

func detect(ctx context.Context, e env) Machine {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	m := Machine{OS: e.OS, Arch: e.Arch, Cores: e.Cores, GPUs: []GPU{}}
	switch e.OS {
	case "linux":
		detectLinux(ctx, e, &m)
	case "windows":
		detectWindows(ctx, e, &m)
	case "darwin":
		detectDarwin(ctx, e, &m)
	default:
		m.note("this system is not one Veritmo reads: RAM, CPU and graphic cards are unknown")
	}
	if e.HasVulkan != nil {
		m.Vulkan = e.HasVulkan()
	}
	return m
}

func goEnv() env { return env{OS: runtime.GOOS, Arch: runtime.GOARCH, Cores: runtime.NumCPU()} }

// backendFor is the backend and the experimental mark of a vendor.
func backendFor(vendor string) (backend string, experimental bool) {
	switch vendor {
	case VendorNVIDIA:
		return BackendCUDA, false
	case VendorApple:
		return BackendMetal, false
	default:
		return BackendVulkan, true
	}
}

func newGPU(vendor, name string, vramMB *int) GPU {
	b, x := backendFor(vendor)
	return GPU{Vendor: vendor, Name: name, VRAMMB: vramMB, Backend: b, Experimental: x}
}

func intp(v int) *int { return &v }
