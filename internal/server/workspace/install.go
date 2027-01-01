package workspace

// install.go: what the dashboard needs to offer "Manage the installation": whether this server runs in a folder that `veritmo setup` installed, the command
// that opens the page of that install, and, for a request that comes from this same machine, a way to open it.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"time"

	"veritmo/internal/platform/proc"
	"veritmo/internal/server/api"
)

// InstallRecordFile is the record `veritmo setup` writes in the install folder (internal/setup.RecordFile). The server cannot import setup (the layers
// of internal/ forbid it): a test of cmd/veritmo keeps the two names equal.
const InstallRecordFile = "install-record.json"

// InstallReport is the `install` of GET /api/environment.
type InstallReport struct {
	// Managed is true when the folder the server runs in holds the record of an install made by `veritmo setup`.
	Managed bool `json:"managed"`
	// Dir is that folder (empty when it is not managed).
	Dir string `json:"dir,omitempty"`
	// Command is what to type to open the page of the install: for a server that is used from another machine, and for whoever prefers the terminal.
	Command string `json:"command"`
	// CanOpen says POST /api/install/manage will open the page for this request: it comes from this machine (not through a proxy), where the page can be reached.
	CanOpen bool `json:"can_open"`
	// ServerOnly says the install was made as the server only: it serves no dashboard and opens on its management page.
	ServerOnly bool `json:"server_only,omitempty"`
}

// recordedDevice is the device (and the backend preferred on its card) the install in the working folder was made for, from its record: "auto" and no
// backend when there is no record, it cannot be read or it holds none (a record from before the choice existed).
func recordedDevice() (device, backend string) {
	dir, err := os.Getwd()
	if err != nil {
		return "auto", ""
	}
	b, err := os.ReadFile(filepath.Join(dir, InstallRecordFile))
	if err != nil {
		return "auto", ""
	}
	var rec struct {
		Device  string `json:"device"`
		Backend string `json:"backend"`
	}
	if json.Unmarshal(b, &rec) != nil || rec.Device == "" {
		return "auto", rec.Backend
	}
	return rec.Device, rec.Backend
}

func (h *Handler) installReport(r *http.Request) InstallReport {
	rep := InstallReport{Command: "veritmo setup", CanOpen: isLocalRequest(r)}
	dir, err := os.Getwd()
	if err != nil {
		return rep
	}
	if _, err := os.Stat(filepath.Join(dir, InstallRecordFile)); err != nil {
		rep.CanOpen = false // nothing to manage: the wizard is for a new install, which is not what the dashboard offers
		return rep
	}
	rep.Managed, rep.Dir = true, dir
	if b, err := os.ReadFile(filepath.Join(dir, InstallRecordFile)); err == nil {
		var rec struct {
			ServerOnly bool `json:"server_only"`
		}
		if json.Unmarshal(b, &rec) == nil {
			rep.ServerOnly = rec.ServerOnly
		}
	}
	q := "'"
	if runtime.GOOS == "windows" {
		q = `"`
	}
	rep.Command = "veritmo setup --dir " + q + dir + q
	return rep
}

// isLocalRequest is whether the request comes from this machine itself: a loopback address and no sign of a proxy (a request that a proxy forwards
// arrives from loopback too, and the person is not at this machine).
func isLocalRequest(r *http.Request) bool {
	for _, h := range []string{"X-Forwarded-For", "Forwarded", "X-Real-Ip", "X-Forwarded-Host"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// the page that `veritmo setup` serves for this install, started by the dashboard: one at a time, reused while it runs
var managePage struct {
	mu  sync.Mutex
	url string
	cmd *exec.Cmd
}

// manageExecutable is the program that is started; the tests replace it.
var manageExecutable = os.Executable

var setupURL = regexp.MustCompile(`https?://127\.0\.0\.1:\d+/\?t=[0-9a-f]+`)

// POST /api/install/manage: starts the page of this install (`veritmo setup --no-browser --dir <folder>`) and answers its address, with its token. Only
// for a request from this machine, and only when the folder holds an install.
func (h *Handler) handleInstallManage(w http.ResponseWriter, r *http.Request) {
	if !isLocalRequest(r) {
		api.WriteError(w, http.StatusForbidden, api.CodeForbidden, "the page of the install opens on the machine where it is: use the command `"+h.installReport(r).Command+"` there")
		return
	}
	rep := h.installReport(r)
	if !rep.Managed {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this folder has no record of an install made by `veritmo setup`")
		return
	}
	url, err := startManagePage(r.Context(), rep.Dir)
	if err != nil {
		api.WriteError(w, http.StatusBadGateway, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]string{"url": url})
}

func startManagePage(ctx context.Context, dir string) (string, error) {
	managePage.mu.Lock()
	defer managePage.mu.Unlock()
	if managePage.cmd != nil && managePage.url != "" {
		return managePage.url, nil
	}
	exe, err := manageExecutable()
	if err != nil {
		return "", err
	}
	// apart: the page lives until the person closes it, not until this request ends, and not until this server stops either (a removal stops it). On Windows the
	// server runs in a job object that ends what is in it when the server ends, so the page asks to start outside it; if the system does not allow that, it
	// starts as before.
	start := func(apart bool) (*exec.Cmd, io.ReadCloser, error) {
		cmd := exec.Command(exe, "setup", "--no-browser", "--show-key", "--dir", dir)
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, nil, err
		}
		if apart {
			proc.DetachApart(cmd)
		} else {
			proc.Detach(cmd)
		}
		return cmd, out, cmd.Start()
	}
	cmd, out, err := start(true)
	if err != nil {
		cmd, out, err = start(false)
	}
	if err != nil {
		return "", err
	}
	found := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(out)
		sent := false
		for sc.Scan() { // keep reading after the address: a full pipe would stop the program
			if !sent {
				if u := setupURL.FindString(sc.Text()); u != "" {
					found <- u
					sent = true
				}
			}
		}
	}()
	go func() { // when the page closes, the next request starts a new one
		_ = cmd.Wait()
		managePage.mu.Lock()
		if managePage.cmd == cmd {
			managePage.cmd, managePage.url = nil, ""
		}
		managePage.mu.Unlock()
	}()
	select {
	case u := <-found:
		managePage.cmd, managePage.url = cmd, u
		return u, nil
	case <-time.After(15 * time.Second):
		_ = proc.KillPID(cmd.Process.Pid)
		return "", errors.New("the page of the install did not say its address in 15 seconds")
	case <-ctx.Done():
		_ = proc.KillPID(cmd.Process.Pid)
		return "", ctx.Err()
	}
}
