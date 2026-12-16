// Package launch decides how the desktop app starts the Veritmo program and reads the address it listens on (openspec add-desktop-app, D2). It has no window and
// no CGO: the app's main.go does the window, this does everything that can be tested without one.
package launch

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"veritmo/internal/platform/proc"
)

// RecordFile is the record `veritmo setup` writes in the install folder (internal/setup.RecordFile): its presence says there is an install there.
const RecordFile = "install-record.json"

// Mode is what the child does: set up an install, or serve the one that exists.
type Mode string

const (
	Setup Mode = "setup"
	Serve Mode = "serve"
)

// Spec is a command to run.
type Spec struct {
	Mode   Mode
	Binary string
	Args   []string
	Dir    string // the working directory ("" keeps the app's)
	Token  string // the session token passed to `serve` ("" for setup, which makes its own)
}

// Installed says whether the folder holds an install made by the setup.
func Installed(dir string) bool {
	if dir == "" {
		return false
	}
	fi, err := os.Stat(filepath.Join(dir, RecordFile))
	return err == nil && fi.Mode().IsRegular()
}

// DefaultDir is the install folder the setup proposes when the person has not chosen one: Veritmo in the home folder.
func DefaultDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, "Veritmo")
	}
	return "Veritmo"
}

// Token makes a random token for one session of the app.
func Token() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ServeArgs are the folders of an install, relative to it: the same as the start script the setup writes (internal/setup.ServeArgs).
func ServeArgs() []string {
	return []string{"--projects-dir", "projects", "--models-dir", "models", "--db", ".orchestrator/orchestrator.db"}
}

// Plan says what to run: with no install in dir, `veritmo setup` on a free port (it makes its own token and prints the address with it); with one, `veritmo
// serve` on a free port with the session token, from the install folder. parentPID is the app's process id, so that the child ends if the app dies; lang is
// the language of the system ("es", "en" or "" for the page's own choice).
func Plan(binary, dir string, parentPID int, lang, token string) Spec {
	if !Installed(dir) {
		return PlanSetup(binary, dir, parentPID, lang)
	}
	pid := strconv.Itoa(parentPID)
	args := append([]string{"serve", "--addr", "127.0.0.1:0", "--token", token, "--print-address-json", "--parent-pid", pid}, ServeArgs()...)
	return Spec{Mode: Serve, Binary: binary, Args: args, Dir: dir, Token: token}
}

// PlanSetup is `veritmo setup` on dir whether or not it holds an install: with one, the page opens on its management screen.
func PlanSetup(binary, dir string, parentPID int, lang string) Spec {
	args := []string{"setup", "--no-browser", "--port", "0", "--print-address-json", "--for-app", "--parent-pid", strconv.Itoa(parentPID), "--dir", dir}
	if lang == "es" || lang == "en" {
		args = append(args, "--lang", lang)
	}
	return Spec{Mode: Setup, Binary: binary, Args: args}
}

// Event is a line the setup prints after its address when it runs with --for-app: {"event":"installed","dir":"..."} when Veritmo is to be opened (from
// that folder), {"event":"exit"} when the person leaves.
type Event struct {
	Event string `json:"event"`
	Dir   string `json:"dir,omitempty"`
}

// PlanUninstall is the page of the setup open on the removal of the install in dir (what the "Uninstall Veritmo…" item of the app shows).
func PlanUninstall(binary, dir string, parentPID int, lang string) Spec {
	s := PlanSetup(binary, dir, parentPID, lang)
	s.Args = append(s.Args, "--uninstall")
	return s
}

// RemoveArchiveIcons runs `veritmo setup --remove-icons` on dir: the desktop app has its own icon and entry, so the ones an install made by the archive left are
// taken away. It only does something for a folder that holds an install, and its answer is not important: a failure is returned for the log.
func RemoveArchiveIcons(ctx context.Context, binary, dir string) (string, error) {
	if !Installed(dir) {
		return "", nil
	}
	cmd := exec.CommandContext(ctx, binary, "setup", "--remove-icons", "--dir", dir)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// Child is a running Veritmo program.
type Child struct {
	Spec   Spec
	URL    string     // the address it printed, with its token
	Events chan Event // what it said after the address (the setup with --for-app); closed when the child ends

	p    *proc.Proc
	done chan struct{}
	err  error // how it ended

	mu   sync.Mutex
	logs []string
}

// maxLogLines is how many of the last lines the child wrote on stderr are kept, for the error view.
const maxLogLines = 60

// Start runs spec and waits until the child prints its address as one line of JSON ({"url": "..."}) on stdout. A child that ends before printing, or does not
// print within wait, is an error that carries the last lines it wrote. For a `serve` the database is brought up to date first (the server refuses to start on
// one that is not migrated).
func Start(ctx context.Context, spec Spec, wait time.Duration) (*Child, error) {
	if spec.Mode == Serve {
		if err := migrate(ctx, spec); err != nil {
			return nil, err
		}
	}
	cmd := exec.Command(spec.Binary, spec.Args...)
	cmd.Dir = spec.Dir
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	p, err := proc.StartHidden(cmd) // the app has no console: a console program it starts must not open a window
	if err != nil {
		return nil, fmt.Errorf("starting %s: %w", filepath.Base(spec.Binary), err)
	}
	c := &Child{Spec: spec, p: p, done: make(chan struct{}), Events: make(chan Event, 8)}
	found := make(chan string, 1)
	var readers sync.WaitGroup
	readers.Add(2)
	go func() {
		defer readers.Done()
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 64*1024), 1<<20)
		sent := false
		for sc.Scan() { // it keeps reading after the address: a full pipe would stop the program
			text := strings.TrimSpace(sc.Text())
			if !sent {
				var line struct {
					URL string `json:"url"`
				}
				if json.Unmarshal([]byte(text), &line) == nil && line.URL != "" {
					found <- line.URL
					sent = true
				}
				continue
			}
			var ev Event
			if json.Unmarshal([]byte(text), &ev) == nil && ev.Event != "" {
				select {
				case c.Events <- ev:
				default: // nobody reads them: the child is not held up
				}
			}
		}
	}()
	go func() {
		defer readers.Done()
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 64*1024), 1<<20)
		for sc.Scan() {
			c.addLog(sc.Text())
		}
	}()
	go func() {
		readers.Wait()
		c.err = cmd.Wait()
		p.Close()
		close(c.Events)
		close(c.done)
	}()
	select {
	case u := <-found:
		c.URL = u
		return c, nil
	case <-c.done:
		return nil, fmt.Errorf("%s ended before it said where it listens (%v)\n%s", filepath.Base(spec.Binary), c.err, c.Logs())
	case <-time.After(wait):
		_ = c.Kill()
		return nil, fmt.Errorf("%s did not say where it listens in %s\n%s", filepath.Base(spec.Binary), wait, c.Logs())
	case <-ctx.Done():
		_ = c.Kill()
		return nil, ctx.Err()
	}
}

func migrate(ctx context.Context, spec Spec) error {
	cmd := exec.CommandContext(ctx, spec.Binary, "data", "migrate", "--db", ".orchestrator/orchestrator.db")
	cmd.Dir = spec.Dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("bringing the database up to date: %w\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (c *Child) addLog(l string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logs = append(c.logs, l)
	if len(c.logs) > maxLogLines {
		c.logs = c.logs[len(c.logs)-maxLogLines:]
	}
}

// Logs are the last lines the child wrote on stderr.
func (c *Child) Logs() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.logs, "\n")
}

// Done is closed when the child has ended; Err says how.
func (c *Child) Done() <-chan struct{} { return c.done }

// Err is how the child ended (nil if it ended by itself with status 0); only meaningful once Done is closed.
func (c *Child) Err() error { return c.err }

// Pid is the process id of the child.
func (c *Child) Pid() int { return c.p.Pid() }

// Kill ends the child and everything it started, now.
func (c *Child) Kill() error {
	if c == nil || c.p == nil {
		return nil
	}
	return c.p.Kill()
}

// ErrNotBuilt is returned when the program the app has to start is not there.
var ErrNotBuilt = errors.New("the veritmo program is not next to the app")

// FindBinary looks for the veritmo program the app starts: VERITMO_BIN if set, else next to the app's own executable.
func FindBinary(self string) (string, error) {
	if b := os.Getenv("VERITMO_BIN"); b != "" {
		return b, nil
	}
	name := "veritmo"
	if os.PathSeparator == '\\' {
		name += ".exe"
	}
	p := filepath.Join(filepath.Dir(self), name)
	if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
		return p, nil
	}
	return "", ErrNotBuilt
}

// base is the address of the child without the path and the token.
func (c *Child) base() (base, token string, err error) {
	u, err := url.Parse(c.URL)
	if err != nil {
		return "", "", err
	}
	return u.Scheme + "://" + u.Host, u.Query().Get("t"), nil
}

// call asks the child something over HTTP with the session token: as a bearer for the server, as the setup's own header for the setup page.
func (c *Child) call(ctx context.Context, method, path string, body any) (int, []byte, error) {
	base, token, err := c.base()
	if err != nil {
		return 0, nil, err
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, rd)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Spec.Mode == Serve {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.Header.Set("X-Setup-Token", token)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, b, nil
}

// Busy says whether the child is doing something that closing the window would cut, and what: for the server a run that is queued or active (or an install in
// its folder), for the setup an install that is running.
func (c *Child) Busy(ctx context.Context) (busy bool, what string, err error) {
	if c.Spec.Mode == Serve {
		code, b, err := c.call(ctx, "GET", "/api/busy", nil)
		if err != nil || code != http.StatusOK {
			return false, "", fmt.Errorf("asking /api/busy: %d %v", code, err)
		}
		var r struct {
			Busy bool   `json:"busy"`
			What string `json:"what"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return false, "", err
		}
		return r.Busy, r.What, nil
	}
	code, b, err := c.call(ctx, "GET", "/setup/api/progress", nil)
	if err != nil || code != http.StatusOK {
		return false, "", fmt.Errorf("asking /setup/api/progress: %d %v", code, err)
	}
	var r struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return false, "", err
	}
	return r.State == "running", "an install", nil
}

// Stop ends the child in an orderly way and waits up to grace for it: the server is asked to stop (`POST /api/shutdown`, which records a run as interrupted), the
// setup is asked to cancel what it installs (what was downloaded stays, and the next install goes on from there) and exit. If the child is still there after
// grace, or cannot be asked, its whole tree is killed. It returns nil when the child is gone.
func (c *Child) Stop(ctx context.Context, grace time.Duration) error {
	if c == nil {
		return nil
	}
	select {
	case <-c.done:
		return nil
	default:
	}
	if c.Spec.Mode == Serve {
		_, _, _ = c.call(ctx, "POST", "/api/shutdown", map[string]any{})
	} else {
		_, _, _ = c.call(ctx, "POST", "/setup/api/cancel", map[string]any{"exit": true})
	}
	select {
	case <-c.done:
		return nil
	case <-time.After(grace):
	case <-ctx.Done():
	}
	if err := c.Kill(); err != nil {
		select {
		case <-c.done:
			return nil
		default:
			return err
		}
	}
	select {
	case <-c.done:
		return nil
	case <-time.After(5 * time.Second):
		return errors.New("the program did not end")
	}
}

// Outcome waits for the child to end and says what it told the app on the way: the folder to open Veritmo from ("installed"), and whether the person left
// ("exit"). For a child that is not the setup with --for-app both are empty.
func (c *Child) Outcome() (installedDir string, exited bool) {
	for ev := range c.Events { // closed when the child ends
		switch ev.Event {
		case "installed":
			installedDir = ev.Dir
		case "exit":
			exited = true
		}
	}
	<-c.done
	return installedDir, exited
}

// What the app does when a child it did not stop ends by itself.
type Action int

const (
	ActQuit  Action = iota // nothing to show: the app ends
	ActFail                // it stopped badly: the error view
	ActServe               // start Veritmo (`serve`) from Next's folder in the same window
)

// Next decides what the app does after a child that ended by itself: err is how it ended, installedDir and exited what it said (see Outcome), dir the folder the
// app was working on. A bad end is shown; "installed" opens Veritmo from that folder; leaving the management of an install goes back to Veritmo; leaving the
// first setup with nothing installed ends the app.
func Next(err error, installedDir string, exited bool, dir string) (Action, string) {
	switch {
	case err != nil:
		return ActFail, ""
	case installedDir != "":
		return ActServe, installedDir
	case exited && Installed(dir):
		return ActServe, dir
	}
	return ActQuit, ""
}

// RemoveInstall runs `veritmo setup --remove-all` on the install folder the app manages (the one it remembers, else the default): what the uninstaller of the
// system calls (the NSIS uninstall section, the .deb's prerm). It never opens a window. The person's data is kept unless withData. It returns what the command
// said; an install that is not there is not an error.
func RemoveInstall(ctx context.Context, binary, configRoot string, withData bool) (string, error) {
	dir := InstallDir(configRoot)
	args := []string{"setup", "--remove-all", "--dir", dir}
	if withData {
		args = append(args, "--with-data")
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}
