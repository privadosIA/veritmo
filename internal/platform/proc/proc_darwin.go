//go:build darwin

package proc

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ps asks the system for one column of one process (LC_ALL=C: the same words in every language).
func ps(pid int, column string) (string, error) {
	cmd := exec.Command("ps", "-o", column+"=", "-p", strconv.Itoa(pid))
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	s := strings.TrimSpace(string(out))
	if err != nil || s == "" {
		return "", errors.New("no such process")
	}
	return s, nil
}

func zombie(pid int) bool {
	s, err := ps(pid, "stat")
	return err == nil && strings.HasPrefix(s, "Z")
}

func rss(pid int) (uint64, error) {
	s, err := ps(pid, "rss")
	if err != nil {
		return 0, err
	}
	kb, err := strconv.ParseUint(s, 10, 64)
	return kb * 1024, err
}

func startTime(pid int) (time.Time, error) {
	s, err := ps(pid, "lstart")
	if err != nil {
		return time.Time{}, err
	}
	// "Mon Dec  4 18:36:12 2026", in the local time zone
	return time.ParseInLocation("Mon Jan _2 15:04:05 2006", s, time.Local)
}
