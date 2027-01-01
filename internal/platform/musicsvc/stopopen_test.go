package musicsvc

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/proc"
)

// TestHelperListener is not a test: it is the program the tests below run as "something this program did not start". It listens on a port of this
// machine, says which, and waits to be ended.
func TestHelperListener(t *testing.T) {
	if os.Getenv("VT_HELPER_LISTENER") == "" {
		t.Skip("run by other tests as a program of its own")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(1)
	}
	fmt.Println("listening", ln.Addr().(*net.TCPAddr).Port)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	time.Sleep(time.Minute)
	os.Exit(0)
}

type stranger struct {
	pid, port int
}

// answers is whether the program still listens: it was not stopped.
func (s stranger) answers() bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(s.port), time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// startStranger runs a program on its own, as a person would start a service by hand.
func startStranger(t *testing.T) stranger {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperListener$")
	cmd.Env = append(os.Environ(), "VT_HELPER_LISTENER=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	proc.Detach(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = proc.KillPID(cmd.Process.Pid)
		_ = cmd.Wait()
	})
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		if rest, ok := strings.CutPrefix(lines.Text(), "listening "); ok {
			port, err := strconv.Atoi(rest)
			if err != nil {
				t.Fatal(err)
			}
			return stranger{pid: cmd.Process.Pid, port: port}
		}
	}
	t.Fatal("the helper did not say where it listens")
	return stranger{}
}

// writeState writes a state file as a version without onThisMachine did: without "local".
func writeState(t *testing.T, h *ServiceHost, name string, st serviceState) string {
	t.Helper()
	if err := os.MkdirAll(h.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(h.StateDir, name+".json")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// What the person runs is not touched: StopOpen goes by the state files, never by a port.
func TestStopOpenDoesNotTouchWhatTheProgramDidNotStart(t *testing.T) {
	h, _ := fakeHost(t)
	other := startStranger(t)
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339)
	untouched := func(t *testing.T) {
		t.Helper()
		stopped, left := h.StopOpen(ctx)
		if len(stopped) != 0 || len(left) != 0 {
			t.Errorf("stopped %v, left %v", stopped, left)
		}
		if !other.answers() {
			t.Fatal("the program of the person was stopped")
		}
	}

	t.Run("a service started by hand, with no state file", untouched)

	t.Run("another program on the port of a service that ended", func(t *testing.T) {
		ended := exec.Command(os.Args[0], "-test.run=^$")
		if err := ended.Run(); err != nil {
			t.Fatal(err)
		}
		p := writeState(t, h, "vt-demo", serviceState{PID: ended.Process.Pid, Port: other.port, Since: now})
		untouched(t)
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Error("the stale state file is still there")
		}
	})

	t.Run("the pid of the file now belongs to another program", func(t *testing.T) {
		start, err := proc.StartTime(other.pid)
		if err != nil {
			t.Fatal(err)
		}
		writeState(t, h, "vt-demo", serviceState{PID: other.pid, Port: other.port, Since: now,
			StartTime: start.Add(-time.Hour).UTC().Format(time.RFC3339Nano)})
		untouched(t)
	})

	t.Run("the same pid and start time, without the mark of this program, long after", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("the mark is read from /proc, which only Linux has")
		}
		start, err := proc.StartTime(other.pid)
		if err != nil {
			t.Fatal(err)
		}
		writeState(t, h, "vt-demo", serviceState{PID: other.pid, Port: other.port,
			Since: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), StartTime: start.UTC().Format(time.RFC3339Nano)})
		untouched(t)
	})
}

// When it cannot be told whether a process is the service that was started, it is left running and said.
func TestStopOpenLeavesAndSaysWhatItCannotTell(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the case needs /proc: elsewhere a file with no start time is stale and nothing is stopped")
	}
	h, _ := fakeHost(t)
	other := startStranger(t)
	// a file of an earlier version with no start time, written a moment ago: isTheService takes such a young process without the mark
	writeState(t, h, "vt-demo", serviceState{PID: other.pid, Port: other.port, Since: time.Now().UTC().Format(time.RFC3339)})
	stopped, left := h.StopOpen(context.Background())
	if len(stopped) != 0 {
		t.Errorf("stopped %v", stopped)
	}
	if len(left) != 1 || left[0].Name != "vt-demo" || left[0].PID != other.pid || left[0].Port != other.port || left[0].Why == "" {
		t.Errorf("left = %+v", left)
	}
	if !other.answers() {
		t.Fatal("the program was stopped")
	}
}

// With a service of an earlier version and a program of the person running at once, only the first is stopped.
func TestStopOpenStopsOnlyItsOwn(t *testing.T) {
	h, l := fakeHost(t)
	other := startStranger(t)
	ctx := context.Background()
	if err := l.Start(ctx, GPUInfo{Index: -1}, other.port); err != nil {
		t.Fatal(err)
	}
	defer l.Stop(ctx)
	p := filepath.Join(h.StateDir, "vt-demo.json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), `,"local":true`, "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	stopped, left := h.StopOpen(ctx)
	if len(stopped) != 1 || stopped[0] != "vt-demo" || len(left) != 0 {
		t.Errorf("stopped %v, left %v, want only vt-demo stopped", stopped, left)
	}
	if !other.answers() {
		t.Fatal("the program of the person, on the same port, was stopped")
	}
}
