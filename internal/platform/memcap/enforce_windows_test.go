//go:build windows

package memcap

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestMemHog is not a test: it is the program the test below starts. It waits a moment (the parent puts it in the job) and then asks for
// 400 MB, which a job limited to 100 MB must refuse.
func TestMemHog(t *testing.T) {
	if os.Getenv("MEMCAP_HOG") != "1" {
		return
	}
	time.Sleep(700 * time.Millisecond)
	b := make([]byte, 400<<20)
	for i := 0; i < len(b); i += 4096 {
		b[i] = 1
	}
	os.Exit(0)
}

func TestJobLimitStopsAChildThatAllocatesTooMuch(t *testing.T) {
	job, err := newLimitedJob(100 << 20)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(job)
	cmd := exec.Command(os.Args[0], "-test.run=TestMemHog")
	cmd.Env = append(os.Environ(), "MEMCAP_HOG=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Error("a child that asks for 400 MB in a job limited to 100 MB must fail, and it succeeded")
	}
}
