//go:build darwin

package machine

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
)

func command(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// Memory returns the total RAM of the machine and the part available for new work, in bytes.
func Memory() (total, available uint64, err error) {
	s, err := command("sysctl", "-n", "hw.memsize")
	if err != nil {
		return 0, 0, err
	}
	total, err = strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, 0, err
	}
	out, err := exec.Command("vm_stat").Output()
	if err != nil {
		return 0, 0, err
	}
	available, ok := vmStatAvailable(out)
	if !ok {
		return 0, 0, errors.New("unexpected output of vm_stat")
	}
	return total, min(available, total), nil
}

// CPU returns the model of the processor and the number of logical cores.
func CPU() (model string, cores int) {
	model, _ = command("sysctl", "-n", "machdep.cpu.brand_string")
	return model, goEnv().Cores
}
