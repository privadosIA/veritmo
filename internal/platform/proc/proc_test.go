package proc

import (
	"bufio"
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestHelperProcess is not a test: it is the program the tests start (the test binary itself, the usual way to have a portable child).
// "parent" starts a "sleeper" child, prints its pid and waits; "sleeper" waits.
func TestHelperProcess(t *testing.T) {
	switch os.Getenv("PROC_HELPER") {
	case "parent":
		child := exec.Command(os.Args[0], "-test.run=TestHelperProcess")
		child.Env = append(os.Environ(), "PROC_HELPER=sleeper")
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		os.Stdout.WriteString(strconv.Itoa(child.Process.Pid) + "\n")
		time.Sleep(time.Minute)
		os.Exit(0)
	case "sleeper":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "graceful":
		// what `veritmo serve` does: SIGINT or SIGTERM (CTRL_C, CTRL_BREAK and the close of the console on Windows) end it cleanly
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		os.Stdout.WriteString("ready\n")
		<-ctx.Done()
		os.Stdout.WriteString("clean shutdown\n")
		os.Exit(0)
	}
}

// helper returns the command of the parent and a function that reads the pid of the child it started.
func helper(t *testing.T, ctx context.Context) (*exec.Cmd, func() int) {
	t.Helper()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=TestHelperProcess")
	cmd.Env = append(os.Environ(), "PROC_HELPER=parent")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	return cmd, func() int {
		line, err := bufio.NewReader(out).ReadString('\n')
		if err != nil {
			t.Fatalf("reading the pid of the child: %v", err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil {
			t.Fatalf("the child pid %q: %v", line, err)
		}
		return pid
	}
}

func gone(pid int) bool { return waitGone(pid, 5*time.Second) }

func TestKillEndsTheWholeTree(t *testing.T) {
	cmd, childPid := helper(t, context.Background())
	p, err := Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	child := childPid()
	if !Alive(p.Pid()) || !Alive(child) {
		t.Fatal("the parent and its child should be running")
	}
	go func() { _ = cmd.Wait() }()
	if err := p.Kill(); err != nil {
		t.Fatalf("Kill: %v", err)
	}
	if !gone(p.Pid()) || !gone(child) {
		t.Errorf("after Kill: parent alive %v, child alive %v", Alive(p.Pid()), Alive(child))
	}
}

func TestCancelEndsTheWholeTree(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd, childPid := helper(t, ctx)
	Prepare(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	child := childPid()
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Wait did not return after the context was cancelled")
	}
	if !gone(cmd.Process.Pid) || !gone(child) {
		t.Errorf("after cancelling: parent alive %v, child alive %v", Alive(cmd.Process.Pid), Alive(child))
	}
}

func TestStopEndsTheTree(t *testing.T) {
	cmd, childPid := helper(t, context.Background())
	p, err := Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	child := childPid()
	go func() { _ = cmd.Wait() }()
	if err := p.Stop(300 * time.Millisecond); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if !gone(p.Pid()) || !gone(child) {
		t.Errorf("after Stop: parent alive %v, child alive %v", Alive(p.Pid()), Alive(child))
	}
}

func TestDetachedProgramIsStoppedByPid(t *testing.T) {
	cmd, childPid := helper(t, context.Background())
	Detach(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	child := childPid()
	go func() { _ = cmd.Wait() }()
	pid := cmd.Process.Pid
	if !Alive(pid) {
		t.Fatal("the detached program should be running")
	}
	if err := StopPID(pid, 300*time.Millisecond); err != nil {
		t.Fatalf("StopPID: %v", err)
	}
	if !gone(pid) || !gone(child) {
		t.Errorf("after StopPID: program alive %v, child alive %v", Alive(pid), Alive(child))
	}
	if err := StopPID(pid, time.Second); err != nil {
		t.Errorf("stopping what is already gone is not an error: %v", err)
	}
}

func TestAliveOfADeadProcess(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=NoSuchTest")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if Alive(cmd.Process.Pid) {
		t.Error("a process that has ended is not alive")
	}
	if Alive(0) || Alive(-1) {
		t.Error("no process has id 0 or a negative one")
	}
	if !Alive(os.Getpid()) {
		t.Error("this process is alive")
	}
}

func TestStartTimeIsStableAndRight(t *testing.T) {
	pid := os.Getpid()
	a, err := StartTime(pid)
	if err != nil {
		t.Fatalf("StartTime: %v", err)
	}
	b, _ := StartTime(pid)
	if !a.Equal(b) {
		t.Errorf("the start time moved: %v then %v", a, b)
	}
	if d := time.Since(a); d < 0 || d > time.Hour {
		t.Errorf("this test started %v ago, not %v: %v", time.Since(a), d, a)
	}
}

func TestRSSOfThisProcess(t *testing.T) {
	n, err := RSS(os.Getpid())
	if err != nil {
		t.Fatalf("RSS: %v", err)
	}
	if n < 1<<20 || n > 64<<30 {
		t.Errorf("a Go test process does not use %d bytes", n)
	}
	if _, err := RSS(1 << 30); err == nil {
		t.Error("a process that does not exist has no memory")
	}
}

// D6: Stop asks first (SIGTERM to the group; CTRL_BREAK on Windows), and a server that handles it shuts down cleanly instead of being killed.
func TestStopLetsAProgramShutDownCleanly(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestHelperProcess")
	cmd.Env = append(os.Environ(), "PROC_HELPER=graceful")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(out)
	if line, _ := r.ReadString('\n'); strings.TrimSpace(line) != "ready" {
		t.Fatalf("the program did not start: %q", line)
	}
	rest := make(chan string, 1)
	go func() { b, _ := io.ReadAll(r); rest <- string(b) }()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	if err := p.Stop(10 * time.Second); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the program was cut instead of shutting down: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the program did not end")
	}
	if got := <-rest; !strings.Contains(got, "clean shutdown") {
		t.Errorf("no clean shutdown in the output: %q", got)
	}
}

// A program that listens is found by its port: what lets an uninstall stop a server nobody recorded.
func TestListenerPIDFindsTheProcessThatListens(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	pid, err := ListenerPID(port)
	if err != nil {
		t.Skipf("this machine cannot tell (no lsof, ss or PowerShell): %v", err)
	}
	if pid != os.Getpid() {
		t.Errorf("the listener is this test (%d), not %d", os.Getpid(), pid)
	}
	ln.Close()
	if pid, err := ListenerPID(port); err == nil {
		t.Errorf("nobody listens now: %d", pid)
	}
	if _, err := ListenerPID(0); err == nil {
		t.Error("0 is not a port")
	}
}

// Stopping the server of an install must not end the program that asks: on Windows the page of the setup that the dashboard opens is a child of the server it
// then stops to remove, and ending the tree used to take the page with it ("network error" in the middle of an uninstall).
func TestTreeToEndLeavesOutTheAskerAndWhatItStarted(t *testing.T) {
	// 1 server -> 2 setup page (the asker) -> 3 a helper of its own; 1 -> 4 a music service -> 5
	children := map[uint32][]uint32{1: {2, 4}, 2: {3}, 4: {5}}
	got := treeToEnd(children, 1, 2)
	want := []uint32{5, 4, 1}
	if len(got) != len(want) {
		t.Fatalf("%v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%v, want %v", got, want)
		}
	}
	// nobody asks from inside: the whole tree, the deepest first and the root last
	if all := treeToEnd(children, 1, 99); len(all) != 5 || all[len(all)-1] != 1 {
		t.Errorf("%v", all)
	}
	// a loop of parent ids ends
	if loop := treeToEnd(map[uint32][]uint32{1: {2}, 2: {1}}, 1, 99); len(loop) == 0 {
		t.Error("the walk gives something and ends")
	}
}
