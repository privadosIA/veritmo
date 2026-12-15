package setup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"veritmo/internal/platform/machine"
	"veritmo/internal/platform/proc"
)

// NativeAddress is where a native install's server listens (the default of `veritmo serve`).
const NativeAddress = "127.0.0.1:4666"

// ProductAddress is where a native install opens: the root of its server (the dashboard) or, when the install is server only, its management page, since
// without a dashboard the root answers a plain-text note. dir is the install folder.
func ProductAddress(dir string) string {
	if rec, ok := LoadRecord(dir); ok && rec.ServerOnly {
		return "http://" + NativeAddress + "/setup/"
	}
	return "http://" + NativeAddress + "/"
}

// AddDashboard turns a server-only install into a full one: the record no longer says server only and the start script no longer leaves the dashboard of the
// release out. The server that runs keeps serving as it was until it starts again. binary is the veritmo program whose release carries the dashboard.
func AddDashboard(dir, system, binary string) error {
	rec, ok := LoadRecord(dir)
	if !ok {
		return ErrNoRecord
	}
	rec.ServerOnly = false
	if err := rec.save(dir); err != nil {
		return err
	}
	_, err := WriteNative(dir, system, binary)
	return err
}

// StartNative writes the folders and the start script of a native install, starts the server apart from this program (it keeps running when the
// setup closes) and waits until it answers, then returns the address of the dashboard. binary is the veritmo program; log is where the server writes.
func StartNative(ctx context.Context, dir, system, binary string) (string, error) {
	script, err := WriteNative(dir, system, binary)
	if err != nil {
		return "", err
	}
	logf, err := os.OpenFile(filepath.Join(dir, "veritmo.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return "", err
	}
	defer logf.Close()
	var cmd *exec.Cmd
	if system == "windows" {
		cmd = exec.Command("cmd", "/c", script)
	} else {
		cmd = exec.Command("sh", script)
	}
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = logf, logf
	proc.Detach(cmd)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("starting the server: %w", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	health := "http://" + NativeAddress + "/api/health"
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			return "", fmt.Errorf("the server stopped right after starting (%w): see %s", err, filepath.Join(dir, "veritmo.log"))
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
		if resp, err := http.Get(health); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				recordServer(dir, cmd.Process.Pid)
				return ProductAddress(dir), nil
			}
		}
	}
	return "", fmt.Errorf("the server did not answer in 90 seconds: see %s", filepath.Join(dir, "veritmo.log"))
}

// OpenProduct gives the address of the product of an install and starts the server first when nobody answers: what `veritmo open` and the icons do. started
// says whether it had to start it.
func OpenProduct(ctx context.Context, dir, system, binary string) (url string, started bool, err error) {
	if _, ok := LoadRecord(dir); !ok {
		return "", false, ErrNoRecord
	}
	if healthProbe(ctx) {
		return ProductAddress(dir), false, nil
	}
	url, err = StartNative(ctx, dir, system, binary)
	return url, err == nil, err
}

// recordServer writes the server of the install in its record, so that a later uninstall can stop it. It is best effort: without it the uninstall asks the
// person to stop the server.
func recordServer(dir string, pid int) {
	rec, _ := LoadRecord(dir)
	srv := &RecordedServer{PID: pid, Port: 4666}
	if t, err := proc.StartTime(pid); err == nil {
		srv.Started = t.UTC().Format(time.RFC3339Nano)
	}
	rec.Server = srv
	_ = rec.save(dir)
}

// StartDocker prepares the Compose stack in dir (the .env of the release's .env.example, never overwriting one) and brings it up. version is the
// release this is ("" when it is not exactly one). It returns the address of the dashboard the server image serves.
func StartDocker(ctx context.Context, dir, version string, out func(string)) (string, error) {
	secret := func() string {
		b := make([]byte, 24)
		_, _ = rand.Read(b)
		return hex.EncodeToString(b)
	}
	uid, gid := 1000, 1000
	if u, err := user.Current(); err == nil {
		if n, err := strconv.Atoi(u.Uid); err == nil {
			uid = n
		}
		if n, err := strconv.Atoi(u.Gid); err == nil {
			gid = n
		}
	}
	ram := 0
	if total, _, err := machine.Memory(); err == nil {
		ram = int(total >> 20)
	}
	if _, err := WriteDockerEnv(dir, secret, uid, gid, version, ram); err != nil {
		return "", err
	}
	for _, c := range ComposeCommands() {
		if out != nil {
			out("$ " + strings.Join(c, " "))
		}
		cmd := exec.CommandContext(ctx, c[0], c[1:]...)
		cmd.Dir = dir
		if b, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("%s: %w: %s", strings.Join(c, " "), err, tail(string(b), 600))
		}
	}
	port, bind := envValue(dir, "SERVER_PORT", "4666"), envValue(dir, "BIND", "127.0.0.1")
	if bind == "0.0.0.0" {
		bind = "127.0.0.1"
	}
	return "http://" + bind + ":" + port + "/", nil
}

func envValue(dir, key, def string) string {
	b, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		return def
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), key+"="); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return def
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return "…" + s[len(s)-n:]
	}
	return s
}
