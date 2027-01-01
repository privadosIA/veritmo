package folders

import (
	"os"
	"path/filepath"
	"strings"
)

// ContainerKind is "lxc", "docker" or another container manager's name, or "" outside one.
func ContainerKind() string {
	if b, err := os.ReadFile("/run/systemd/container"); err == nil {
		return strings.TrimSpace(string(b))
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return "docker"
	}
	return os.Getenv("container")
}

// DefaultEnv is what the check knows about this machine: where the program is, which container it runs in, the home folder.
func DefaultEnv(installDir, dbPath string) Env {
	e := Env{GOOS: goos(), InstallDir: installDir, Container: ContainerKind()}
	e.Home, _ = os.UserHomeDir()
	e.ContainProgram = []string{installDir}
	for _, d := range []string{"bin", "web", "docs", "scripts", ".orchestrator", "config"} {
		e.InsideProgram = append(e.InsideProgram, filepath.Join(installDir, d))
	}
	if dbPath != "" {
		e.InsideProgram = append(e.InsideProgram, filepath.Dir(dbPath))
	}
	if exe, err := os.Executable(); err == nil {
		e.InsideProgram = append(e.InsideProgram, filepath.Dir(exe))
	}
	return e
}

// GOOS is the system the program runs on, as the folders package sees it.
func GOOS() string { return goos() }
