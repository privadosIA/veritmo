//go:build windows

package machine

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Memory returns the total RAM of the machine and the part available for new work, in bytes.
func Memory() (total, available uint64, err error) {
	s := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	r, _, e := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&s)))
	if r == 0 {
		return 0, 0, e
	}
	return s.TotalPhys, s.AvailPhys, nil
}

// CPU returns the model of the processor and the number of logical cores.
func CPU() (model string, cores int) {
	if s, ok := (hklm{}).String(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString"); ok {
		model = strings.TrimSpace(s)
	}
	return model, goEnv().Cores
}
