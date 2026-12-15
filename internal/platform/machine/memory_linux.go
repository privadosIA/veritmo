//go:build linux

package machine

import (
	"errors"
	"os"

	"veritmo/internal/platform/cgroup"
)

// Memory returns the total RAM of the machine and the part available for new work, in bytes.
func Memory() (total, available uint64, err error) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0, err
	}
	t, a, ok := meminfoBytes(b)
	if !ok || t == 0 {
		return 0, 0, errors.New("MemTotal or MemAvailable missing in /proc/meminfo")
	}
	// under a limit of the system (a container, a service) what there is, and what is left of it, is the limit's: /proc/meminfo is the machine's
	if cg, err := os.ReadFile("/proc/self/cgroup"); err == nil {
		t, a = limitedBy(string(cg), cgroup.Read, t, a)
	}
	return t, a, nil
}

// CPU returns the model of the processor and the number of logical cores.
func CPU() (model string, cores int) {
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		model, cores = cpuinfo(b)
	}
	return model, max(cores, goEnv().Cores)
}
