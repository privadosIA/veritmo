//go:build windows

package machine

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"veritmo/internal/platform/runner"
)

func osEnv() env {
	e := goEnv()
	e.FS = osFS{}
	e.Run = runner.NewExecRunner() // nvidia-smi.exe ships with the NVIDIA driver
	e.Reg = hklm{}
	e.TotalRAM = totalRAM
	e.HasVulkan = func() bool {
		return anyFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "vulkan-1.dll"))
	}
	return e
}

// memoryStatusEx is the MEMORYSTATUSEX structure of GlobalMemoryStatusEx.
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func totalRAM() (uint64, error) {
	s := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	r, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&s)))
	if r == 0 {
		return 0, err
	}
	return s.TotalPhys, nil
}

// hklm reads HKEY_LOCAL_MACHINE.
type hklm struct{}

func open(path string) (registry.Key, error) {
	return registry.OpenKey(registry.LOCAL_MACHINE, path, registry.READ)
}

func (hklm) SubKeys(path string) ([]string, error) {
	k, err := open(path)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	return k.ReadSubKeyNames(-1)
}

func (hklm) String(path, name string) (string, bool) {
	k, err := open(path)
	if err != nil {
		return "", false
	}
	defer k.Close()
	s, _, err := k.GetStringValue(name)
	return s, err == nil
}

func (hklm) Uint(path, name string) (uint64, bool) {
	k, err := open(path)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	if n, _, err := k.GetIntegerValue(name); err == nil {
		return n, true
	}
	b, _, err := k.GetBinaryValue(name)
	if err != nil {
		return 0, false
	}
	return qword(b)
}

// qword reads a registry number stored as a DWORD, a QWORD or little-endian bytes.
func qword(b []byte) (uint64, bool) {
	switch {
	case len(b) >= 8:
		return binary.LittleEndian.Uint64(b), true
	case len(b) >= 4:
		return uint64(binary.LittleEndian.Uint32(b)), true
	}
	return 0, false
}
