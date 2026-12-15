//go:build linux

package proc

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// statFields are the fields of /proc/<pid>/stat after the command name, which may hold spaces and parentheses: the state is the first.
func statFields(pid int) ([]string, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return nil, err
	}
	i := strings.LastIndexByte(string(b), ')')
	if i < 0 || len(b) <= i+2 {
		return nil, errors.New("unexpected /proc/<pid>/stat")
	}
	return strings.Fields(string(b)[i+2:]), nil
}

func zombie(pid int) bool {
	f, err := statFields(pid)
	return err == nil && len(f) > 0 && f[0] == "Z"
}

func rss(pid int) (uint64, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			f := strings.Fields(rest)
			if len(f) > 0 {
				kb, err := strconv.ParseUint(f[0], 10, 64)
				return kb * 1024, err
			}
		}
	}
	return 0, nil
}

// startTime: field 22 of /proc/<pid>/stat is the start in clock ticks (USER_HZ, 100 on every Linux) since the boot, whose time is btime of /proc/stat.
func startTime(pid int) (time.Time, error) {
	f, err := statFields(pid)
	if err != nil || len(f) < 20 {
		return time.Time{}, errors.New("cannot read the start time")
	}
	ticks, err := strconv.ParseUint(f[19], 10, 64) // field 22 counts from the pid: after the name it is the 20th
	if err != nil {
		return time.Time{}, err
	}
	st, err := os.ReadFile("/proc/stat")
	if err != nil {
		return time.Time{}, err
	}
	for _, line := range strings.Split(string(st), "\n") {
		if rest, ok := strings.CutPrefix(line, "btime "); ok {
			boot, err := strconv.ParseInt(strings.TrimSpace(rest), 10, 64)
			if err != nil {
				return time.Time{}, err
			}
			return time.Unix(boot+int64(ticks/100), int64(ticks%100)*10_000_000), nil
		}
	}
	return time.Time{}, errors.New("no btime in /proc/stat")
}
