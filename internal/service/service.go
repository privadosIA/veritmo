// Package service installs `veritmo serve` as a systemd service (spec headless-install: "The server can run as a service"). It writes a unit and an
// environment file that only the service can read, enables the unit and removes both again; what it does to the system goes through a Runner, so that the tests
// check the files and the commands without systemd.
package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"veritmo/internal/platform/legacyname"
)

// Name is the unit's name.
const Name = "veritmo.service"

// DefaultAddr is where the server listens unless it is told otherwise: this machine only.
const DefaultAddr = "127.0.0.1:4666"

// ErrNoToken is the refusal to expose the server beyond this machine without an access token (the same rule `veritmo serve` has).
var ErrNoToken = errors.New("refusing to listen beyond this machine without an access token: give --token or --generate-token")

// Options say what the service runs and how.
type Options struct {
	// Binary is the absolute path of the veritmo program, Dir the install folder (the working directory of the server, where it looks for bin/).
	Binary string
	Dir    string
	// Addr is the listen address; Token the access token (empty only on loopback).
	Addr  string
	Token string
	// System is a unit of the whole machine (root); otherwise it is the unit of the user's own systemd instance. User and Group are the account a system unit
	// runs as (empty: root).
	System      bool
	User, Group string
	// MediaDir is a folder outside the install (a mount shared with other machines) where what Veritmo makes (videos, music, pictures: the projects) is kept
	// (MEDIA_DIR): a light install holds the program only. Empty: it stays in the install folder.
	MediaDir string
	// ModelsDir is a folder outside the install where the models are kept (MODELS_DIR); models/ of the install becomes a link to it while empty.
	ModelsDir string
	// NoLinger leaves the account of a user unit as it is: by default `loginctl enable-linger` is run, so that the service goes on without a login, and that
	// stays on (removing the service does not undo it: other services of the account may rely on it).
	NoLinger bool
	// Root is put before the paths of a system unit: empty for the real machine, a folder in the tests.
	Root string
}

// IsLoopbackAddr reports whether a listen address binds only to loopback. Empty hosts (":4666") and unspecified ones (0.0.0.0, ::) are not.
func IsLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// GenerateToken makes a random access token: 12 random bytes (96 bits), in hex: 24 characters, enough against guessing (the server also limits failed attempts) and short
// enough to live in a link.
func GenerateToken() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Paths are the unit and the environment file of a service. home is the home folder of the user (for the user unit); root goes before the paths of a system
// unit (empty on a real machine).
func Paths(root string, system bool, home string) (unit, env string) {
	if system {
		return filepath.Join(root, "/etc/systemd/system", Name), filepath.Join(root, "/etc/veritmo/env")
	}
	return filepath.Join(home, ".config", "systemd", "user", Name), filepath.Join(home, ".config", "veritmo", "env")
}

// quote writes a word of a systemd command line, in double quotes when it has anything that would split it.
func quote(s string) string {
	if !strings.ContainsAny(s, " \t\"'\\") {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// serveArgs are the arguments of `veritmo serve` for an install folder: the same the start script of the install has (the folders are relative to it).
var serveArgs = "--projects-dir projects --models-dir models --db .orchestrator/orchestrator.db"

// Unit is the text of the unit: it goes to the install folder, brings the database up to date (the server refuses to start on one that is not migrated),
// serves, restarts if it fails and stops on SIGTERM (which the server already handles as a clean shutdown). The address comes from the environment file.
func Unit(o Options, envPath string) string {
	var b strings.Builder
	b.WriteString("# Written by `veritmo service install`: starts Veritmo at boot. `veritmo service remove` takes it away.\n")
	b.WriteString("[Unit]\nDescription=Veritmo\n")
	if o.System { // the manager of a user has no such target
		b.WriteString("After=network-online.target\nWants=network-online.target\n")
	}
	b.WriteString("\n")
	b.WriteString("[Service]\nType=simple\n")
	fmt.Fprintf(&b, "WorkingDirectory=%s\n", o.Dir)
	fmt.Fprintf(&b, "EnvironmentFile=%s\n", envPath)
	if o.System && o.User != "" {
		fmt.Fprintf(&b, "User=%s\n", o.User)
		if o.Group != "" {
			fmt.Fprintf(&b, "Group=%s\n", o.Group)
		}
	}
	if o.System { // a system service has no user bus for `systemd-run --user`: the unit itself puts the memory cap (the same 85% of the RAM that serve uses)
		b.WriteString("Environment=MEM_MAX=off\nMemoryMax=85%\nMemorySwapMax=0\n")
	}
	fmt.Fprintf(&b, "ExecStartPre=%s data migrate --db .orchestrator/orchestrator.db\n", quote(o.Binary))
	args := serveArgs
	if o.ModelsDir != "" { // the flag would win over MODELS_DIR of the environment file
		args = strings.Replace(args, " --models-dir models", "", 1)
	}
	fmt.Fprintf(&b, "ExecStart=%s serve --addr ${VERITMO_ADDR} %s\n", quote(o.Binary), args)
	b.WriteString("Restart=on-failure\nRestartSec=5\nKillSignal=SIGTERM\nTimeoutStopSec=60\n\n")
	b.WriteString("[Install]\n")
	if o.System {
		b.WriteString("WantedBy=multi-user.target\n")
	} else {
		b.WriteString("WantedBy=default.target\n")
	}
	return b.String()
}

// EnvFile is the environment file: the address and the token, which `veritmo serve` reads (VERITMO_TOKEN). It is written readable by its owner only.
func EnvFile(o Options) string {
	var b strings.Builder
	b.WriteString("# Written by `veritmo service install`. Only the service can read it: it holds the access token.\n")
	fmt.Fprintf(&b, "VERITMO_ADDR=%s\n", o.Addr)
	if o.Token != "" {
		fmt.Fprintf(&b, "VERITMO_TOKEN=%s\n", o.Token)
	}
	if o.MediaDir != "" {
		fmt.Fprintf(&b, "MEDIA_DIR=%s\n", o.MediaDir)
	}
	if o.ModelsDir != "" {
		fmt.Fprintf(&b, "MODELS_DIR=%s\n", o.ModelsDir)
	}
	return b.String()
}

// ReadToken is the token an environment file already holds, "" when it has none or the file is not there.
func ReadToken(envPath string) string {
	raw, err := os.ReadFile(envPath)
	if err != nil {
		return ""
	}
	vars := map[string]string{}
	for _, l := range strings.Split(string(raw), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			vars[k] = strings.TrimSpace(v)
		}
	}
	return legacyname.Lookup(func(name string) string { return vars[name] }, "TOKEN") // the file may still use a former name
}

// ErrNoEnvFile is what changing the token says when there is no service here: its environment file is not there.
var ErrNoEnvFile = errors.New("there is no Veritmo service here (its environment file is not there): veritmo service install makes one")

// NewToken puts a new random access token in the environment file, in place of the one it has (under whatever name it had it), and gives it back. The rest of
// the file stays as it was. The service has to be restarted to ask for the new one.
func NewToken(envPath string) (string, error) {
	raw, err := os.ReadFile(envPath)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNoEnvFile
	}
	if err != nil {
		return "", err
	}
	old := ReadToken(envPath)
	fresh, err := GenerateToken()
	if err != nil {
		return "", err
	}
	var keep []string
	for _, l := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok && strings.HasSuffix(k, "_TOKEN") && (old == "" || strings.TrimSpace(v) == old) {
			continue // the token, whether it is called VERITMO_TOKEN or by a former name
		}
		keep = append(keep, l)
	}
	keep = append(keep, "VERITMO_TOKEN="+fresh)
	if err := writeFile(envPath, []byte(strings.Join(keep, "\n")+"\n"), 0o600, 0o700); err != nil {
		return "", err
	}
	return fresh, nil
}

// Restart restarts the service so that it asks for what its environment file says now.
func Restart(system bool, run Runner) error {
	args := []string{"restart", Name}
	if !system {
		args = append([]string{"--user"}, args...)
	}
	if out, err := run("systemctl", args...); err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(out))
	}
	return nil
}

// Runner runs a program of the system (systemctl, loginctl) and gives back what it wrote.
type Runner func(name string, args ...string) (string, error)

// Result is what an install did, for the person to read.
type Result struct {
	UnitPath, EnvPath string
	Addr              string
	// Token is the access token the service requires ("" on loopback with none); Generated says it was made now (and is shown only now), Kept that the
	// environment file already had one that was left as it was.
	Token     string
	Generated bool
	Kept      bool
	// Linger says the user's services were set to run without a login (a user unit).
	Linger bool
}

// Install writes the environment file and the unit, tells systemd and starts the service now unless noStart. generate makes a token when none was given and
// the file has none either. home is the user's home folder and account the user's name (for the lingering of a user unit).
func Install(o Options, generate, noStart bool, home, account string, run Runner) (Result, error) {
	if !filepath.IsAbs(o.Binary) || !filepath.IsAbs(o.Dir) {
		return Result{}, errors.New("the program and the install folder must be absolute paths")
	}
	if o.MediaDir != "" && !filepath.IsAbs(o.MediaDir) {
		return Result{}, errors.New("--media-dir must be an absolute path")
	}
	if o.ModelsDir != "" && !filepath.IsAbs(o.ModelsDir) {
		return Result{}, errors.New("--models-dir must be an absolute path")
	}
	if _, _, err := net.SplitHostPort(o.Addr); err != nil {
		return Result{}, fmt.Errorf("--addr %q is not host:port: %w", o.Addr, err)
	}
	unitPath, envPath := Paths(o.Root, o.System, home)
	_, realEnv := Paths("", o.System, home) // what the unit says, whatever folder the files are written in
	res := Result{UnitPath: unitPath, EnvPath: envPath, Addr: o.Addr}
	switch {
	case o.Token != "":
	case ReadToken(envPath) != "":
		o.Token, res.Kept = ReadToken(envPath), true
	case generate:
		t, err := GenerateToken()
		if err != nil {
			return Result{}, err
		}
		o.Token, res.Generated = t, true
	}
	if !IsLoopbackAddr(o.Addr) && o.Token == "" {
		return Result{}, ErrNoToken
	}
	res.Token = o.Token

	if err := writeFile(envPath, []byte(EnvFile(o)), 0o600, 0o700); err != nil {
		return Result{}, err
	}
	if err := writeFile(unitPath, []byte(Unit(o, realEnv)), 0o644, 0o755); err != nil {
		return Result{}, err
	}
	ctl := func(args ...string) error {
		if !o.System {
			args = append([]string{"--user"}, args...)
		}
		if out, err := run("systemctl", args...); err != nil {
			return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(out))
		}
		return nil
	}
	if err := ctl("daemon-reload"); err != nil {
		return res, err
	}
	enable := []string{"enable", Name}
	if !noStart {
		enable = []string{"enable", "--now", Name}
	}
	if err := ctl(enable...); err != nil {
		return res, err
	}
	if !o.System && !o.NoLinger && account != "" {
		// a user unit stops with the last session unless the account lingers
		if out, err := run("loginctl", "enable-linger", account); err != nil {
			return res, fmt.Errorf("loginctl enable-linger %s: %w: %s", account, err, strings.TrimSpace(out))
		}
		res.Linger = true
	}
	return res, nil
}

// Remove disables and stops the unit and deletes it and its environment file. A service that was never installed is not an error.
func Remove(root string, system bool, home string, run Runner) (removed []string, err error) {
	unitPath, envPath := Paths(root, system, home)
	user := []string{}
	if !system {
		user = []string{"--user"}
	}
	ctl := func(args ...string) (string, error) {
		return run("systemctl", append(append([]string{}, user...), args...)...)
	}
	_, _ = ctl("disable", "--now", Name) // not loaded: nothing to stop
	for _, p := range []string{unitPath, envPath} {
		if err := os.Remove(p); err == nil {
			removed = append(removed, p)
		} else if !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
	}
	if out, err := ctl("daemon-reload"); err != nil {
		return removed, fmt.Errorf("systemctl daemon-reload: %w: %s", err, strings.TrimSpace(out))
	}
	return removed, nil
}

// Status is what `systemctl status` says about the unit, and whether the call succeeded (systemctl exits non-zero for a service that is not running).
func Status(system bool, run Runner) (string, error) {
	args := []string{"status", Name, "--no-pager"}
	if !system {
		args = append([]string{"--user"}, args...)
	}
	return run("systemctl", args...)
}

// writeFile writes a file whole and in one step (a half-written unit or token file never exists), making its folder when it is not there.
func writeFile(path string, data []byte, mode, dirMode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".veritmo-service-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, mode); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
