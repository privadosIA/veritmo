//go:build !windows

package benchmark

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Cancelling a test ends the program and also what the program started (the music pipeline starts ace-lm and ace-synth, the clip one starts Chrome): nothing
// keeps running behind the page, using the graphics card of a person who pressed Cancel.
func TestCancellingATestEndsTheProgramAndItsChildren(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	// the "program" starts a child that lives on its own, writes its pid and waits
	script := "sleep 300 & echo $! > " + pidFile + "; wait"
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan Execution, 1)
	go func() { done <- RealRun(ctx, "/bin/sh", []string{"-c", script}, dir, nil) }()
	var pid int
	for i := 0; i < 100 && pid == 0; i++ {
		time.Sleep(50 * time.Millisecond)
		if b, err := os.ReadFile(pidFile); err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
	}
	if pid == 0 {
		t.Fatal("the program did not start its child")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the run did not end when it was cancelled")
	}
	for i := 0; i < 40; i++ {
		if exec.Command("kill", "-0", strconv.Itoa(pid)).Run() != nil {
			return // gone
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = exec.Command("kill", "-9", strconv.Itoa(pid)).Run()
	t.Fatalf("the child (%d) of the program is still running after cancelling", pid)
}

func TestVRAMIsReadFromNvidiaSmiAndTheGrowthOverTheBaseIsKept(t *testing.T) {
	base := parseVRAM("612\n1034\n")
	if len(base) != 2 || base[0] != 612 || base[1] != 1034 {
		t.Fatalf("base = %v", base)
	}
	peak := maxOver(base, parseVRAM("5800\n1040\n"), 0)
	peak = maxOver(base, parseVRAM("700\n1040\n"), peak) // a later, lower reading does not lower the peak
	if peak != 5188 {
		t.Fatalf("peak = %d, want 5188", peak)
	}
	if parseVRAM("N/A\n") != nil {
		t.Fatal("a reading that is not a number must read as nothing")
	}
}
