package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAddressJSONIsOneLineWithAnAddressABrowserCanUse(t *testing.T) {
	tcp := func(s string) net.Addr { a, _ := net.ResolveTCPAddr("tcp", s); return a }
	for _, c := range []struct {
		addr  net.Addr
		token string
		want  string
	}{
		{tcp("127.0.0.1:53121"), "abc", `{"url":"http://127.0.0.1:53121/?t=abc"}`},
		{tcp("127.0.0.1:53121"), "", `{"url":"http://127.0.0.1:53121/"}`},
		{tcp("0.0.0.0:4666"), "t", `{"url":"http://127.0.0.1:4666/?t=t"}`},
		{tcp("[::]:4666"), "t", `{"url":"http://127.0.0.1:4666/?t=t"}`},
		{tcp("127.0.0.1:1"), "a b&c", `{"url":"http://127.0.0.1:1/?t=a+b%26c"}`},
	} {
		got := addressJSON(c.addr, c.token)
		if got != c.want {
			t.Errorf("%v: %s, want %s", c.addr, got, c.want)
		}
		var one struct{ URL string }
		if json.Unmarshal([]byte(got), &one) != nil || strings.Contains(got, "\n") {
			t.Errorf("not one line of JSON: %q", got)
		}
	}
	var b bytes.Buffer
	printURLJSON(&b, "http://127.0.0.1:9/?t=x")
	if b.String() != "{\"url\":\"http://127.0.0.1:9/?t=x\"}\n" {
		t.Errorf("%q", b.String())
	}
}

func TestWatchParentCallsGoneWhenTheParentDisappearsAndNeverWithoutOne(t *testing.T) {
	var alive atomic.Bool
	alive.Store(true)
	gone := make(chan struct{}, 1)
	go watchParentWith(alive.Load, 1, 5*time.Millisecond, make(chan struct{}), func() { gone <- struct{}{} })
	select {
	case <-gone:
		t.Fatal("the parent is alive")
	case <-time.After(60 * time.Millisecond):
	}
	alive.Store(false)
	select {
	case <-gone:
	case <-time.After(time.Second):
		t.Fatal("the parent went away and nobody was told")
	}
	// no parent id: nothing to watch
	called := make(chan struct{}, 1)
	go watchParentWith(func() bool { return false }, 0, time.Millisecond, make(chan struct{}), func() { called <- struct{}{} })
	select {
	case <-called:
		t.Error("with no parent it must not call")
	case <-time.After(40 * time.Millisecond):
	}
	// stopped from outside: it ends without calling
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		watchParentWith(func() bool { return true }, 1, time.Millisecond, stop, func() { t.Error("called") })
		close(done)
	}()
	close(stop)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("it did not end when stopped")
	}
}

func TestWatchParentSeesARealProcessEnd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	cmd := exec.Command("sleep", "0.5")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	go func() { _ = cmd.Wait() }()
	gone := make(chan struct{}, 1)
	go watchParent(cmd.Process.Pid, 50*time.Millisecond, make(chan struct{}), func() { gone <- struct{}{} })
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the process ended and watchParent never said so")
	}
}

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *lockedBuf) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// The app's way of starting the server: a free port, the address as one JSON line on stdout (the rest on stderr), a token, and the end of the server when the
// process that started it disappears.
func TestServeForTheAppPrintsItsAddressAsJSONAndEndsWithItsParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	t.Setenv("VERITMO_TOKEN", "")
	isolate(t)
	parent := exec.Command("sleep", "4")
	if err := parent.Start(); err != nil {
		t.Skip(err)
	}
	go func() { _ = parent.Wait() }()
	t.Cleanup(func() { _ = parent.Process.Kill() })
	var out, errb lockedBuf
	done := make(chan int, 1)
	go func() {
		done <- runServe([]string{"--addr", "127.0.0.1:0", "--token", "sesion", "--print-address-json", "--parent-pid", itoaPID(parent.Process.Pid),
			"--projects-dir", t.TempDir(), "--db", migrated(t)}, &out, &errb)
	}()
	var line string
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && line == "" {
		sc := bufio.NewScanner(strings.NewReader(out.String()))
		if sc.Scan() {
			line = sc.Text()
		}
		time.Sleep(50 * time.Millisecond)
	}
	var addr struct{ URL string }
	if err := json.Unmarshal([]byte(line), &addr); err != nil || !strings.HasPrefix(addr.URL, "http://127.0.0.1:") || !strings.HasSuffix(addr.URL, "/?t=sesion") || strings.Contains(addr.URL, ":0/") {
		t.Fatalf("the first line of stdout must be the address as JSON: %q (stderr: %s)", line, errb.String())
	}
	if n := strings.Count(strings.TrimSpace(out.String()), "\n"); n != 0 {
		t.Errorf("stdout has more than the JSON line: %q", out.String())
	}
	if !strings.Contains(errb.String(), "veritmo serve listening") {
		t.Errorf("what the program says goes to stderr: %q", errb.String())
	}
	req, _ := http.NewRequest("GET", strings.TrimSuffix(strings.SplitN(addr.URL, "?", 2)[0], "/")+"/api/health", nil)
	req.Header.Set("Authorization", "Bearer sesion")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the address does not answer: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("health: %d %s", resp.StatusCode, body)
	}
	// the parent goes away: the server ends by itself
	_ = parent.Process.Kill()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("it ended with %d: %s", code, errb.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the server did not end when its parent disappeared")
	}
}

func itoaPID(n int) string { b, _ := json.Marshal(n); return string(b) }

// The same for `veritmo setup`: the page's address (with its token) as one JSON line, and the end with the parent.
func TestSetupForTheAppPrintsItsAddressAsJSONAndEndsWithItsParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	isolate(t)
	parent := exec.Command("sleep", "4")
	if err := parent.Start(); err != nil {
		t.Skip(err)
	}
	go func() { _ = parent.Wait() }()
	t.Cleanup(func() { _ = parent.Process.Kill() })
	var out, errb lockedBuf
	done := make(chan int, 1)
	go func() {
		done <- runSetup([]string{"--no-browser", "--port", "0", "--print-address-json", "--parent-pid", itoaPID(parent.Process.Pid), "--dir", t.TempDir() + "/veritmo"}, &out, &errb)
	}()
	var line string
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && line == "" {
		sc := bufio.NewScanner(strings.NewReader(out.String()))
		if sc.Scan() {
			line = sc.Text()
		}
		time.Sleep(50 * time.Millisecond)
	}
	var addr struct{ URL string }
	if err := json.Unmarshal([]byte(line), &addr); err != nil || !strings.HasPrefix(addr.URL, "http://127.0.0.1:") || !strings.Contains(addr.URL, "/?t=") || strings.Contains(addr.URL, ":0/") {
		t.Fatalf("the first line of stdout must be the address as JSON: %q (stderr: %s)", line, errb.String())
	}
	if strings.Count(strings.TrimSpace(out.String()), "\n") != 0 || !strings.Contains(errb.String(), "Veritmo setup") {
		t.Errorf("stdout is only the JSON line, the rest is stderr: %q / %q", out.String(), errb.String())
	}
	_ = parent.Process.Kill()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("it ended with %d: %s", code, errb.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the setup did not end when its parent disappeared")
	}
}
