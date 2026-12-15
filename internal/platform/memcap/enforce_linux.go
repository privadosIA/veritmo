//go:build linux

package memcap

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"veritmo/internal/platform/cgroup"
)

// cappedEnv marks the program that systemd-run started, so it does not start itself again.
const cappedEnv = "VERITMO_MEM_CAPPED"

func enforce(limit uint64, args []string) (string, error) {
	if os.Getenv(cappedEnv) == "1" {
		return fmt.Sprintf("memory cap: %s (systemd-run)", Size(limit)), nil
	}
	if cgroup, err := os.ReadFile("/proc/self/cgroup"); err == nil && cgroupCapped(string(cgroup), readCgroupFile) {
		return "memory cap: this program already runs under a limit of the system (serve.sh or a container); it is kept", nil
	}
	sr, err := exec.LookPath("systemd-run")
	if err != nil {
		return "systemd-run not found: starting without a memory cap", nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("memory cap: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Memory cap: %s (--mem-max off to remove it).\n", Size(limit))
	argv := append([]string{"systemd-run", "--user", "--scope", "-q", "-p", "MemoryMax=" + strconv.FormatUint(limit, 10), "-p", "MemorySwapMax=0", exe}, args...)
	// replaces this process: on success there is no return
	err = syscall.Exec(sr, argv, append(os.Environ(), cappedEnv+"=1"))
	return "", fmt.Errorf("memory cap: could not start systemd-run: %w", err)
}

func readCgroupFile(path string) ([]byte, error) { return os.ReadFile(path) }

// cgroupCapped reads the contents of /proc/self/cgroup and says whether the cgroup of the process, or one above it, has a memory limit
// (cgroup v2: memory.max other than "max"), the root it sees included: a container's own limit sits there. read returns a file of /sys/fs/cgroup.
func cgroupCapped(procCgroup string, read func(string) ([]byte, error)) bool {
	return cgroup.Limited(procCgroup, read)
}
