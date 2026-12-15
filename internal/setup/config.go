package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// NativeFolders are the folders a native install makes under its install folder, next to bin/ that the install fills.
var NativeFolders = []string{"projects", "models", ".orchestrator"}

// ServeArgs are the arguments of `veritmo serve` for an install in dir: the folders of the install, relative to it (the server runs with the
// install folder as its working directory, which is where it looks for bin/).
func ServeArgs() []string {
	return []string{"--projects-dir", "projects", "--models-dir", "models", "--db", ".orchestrator/orchestrator.db"}
}

// StartScript is the file that starts the server of a native install: it goes to the install folder, brings the database up to date (the server
// refuses to start on one that is not migrated) and serves, with the dashboard of the release at the root. system is linux, macos or windows;
// binary is the path of the veritmo program (the one that is running the setup).
func StartScript(system, dir, binary string, serverOnly bool) (name, content string) {
	args := strings.Join(ServeArgs(), " ")
	if serverOnly {
		args += " --no-web" // the server only: the dashboard that travels with the release is not served
	}
	if system == "windows" {
		return "start-veritmo.cmd", fmt.Sprintf("@echo off\r\ncd /d \"%s\"\r\n\"%s\" data migrate --db .orchestrator\\orchestrator.db || exit /b 1\r\n\"%s\" serve %s\r\n",
			dir, binary, binary, strings.ReplaceAll(args, "/", `\`))
	}
	return "start-veritmo.sh", fmt.Sprintf("#!/bin/sh\n# Written by `veritmo setup`: starts the server of this install.\ncd %s || exit 1\n%s data migrate --db .orchestrator/orchestrator.db || exit 1\nexec %s serve %s\n",
		shellQuote(dir), shellQuote(binary), shellQuote(binary), args)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// WriteNative makes the folders of a native install and writes its start script into dir. It is the last step of the install: until it
// ran, nothing says the install is ready.
func WriteNative(dir, system, binary string) (script string, err error) {
	if dir == "" {
		return "", errors.New("setup: no install folder")
	}
	for _, f := range NativeFolders {
		if err := os.MkdirAll(filepath.Join(dir, f), 0o755); err != nil {
			return "", err
		}
	}
	rec, _ := LoadRecord(dir)
	name, content := StartScript(system, dir, binary, rec.ServerOnly)
	script = filepath.Join(dir, name)
	mode := os.FileMode(0o755)
	if err := os.WriteFile(script, []byte(content), mode); err != nil {
		return "", err
	}
	return script, nil
}

// Docker mode.

var (
	emptySecret = regexp.MustCompile(`^([A-Z0-9_]*(?:PASSWORD|TOKEN))=$`)
	versionLine = regexp.MustCompile(`^#?VERSION=`)
)

// DockerEnv makes the .env of the Compose stack from .env.example, with the rules of scripts/compose-init.sh: every secret that is empty gets a generated
// value, UID and GID are the user's, VERSION is the release this is (when it is exactly one), and the server's memory cap is 24g on a machine of
// 40 GiB of RAM or less (the example's default is above the RAM of a 32 GB machine, where the kernel would kill the server before the cap applied).
// secret makes a value; version is "" when this is not exactly a release; ramMB is 0 when it is not known (the cap is then left as it is).
func DockerEnv(example string, secret func() string, uid, gid int, version string, ramMB int) string {
	lines := strings.Split(example, "\n")
	versionSet := false
	for i, l := range lines {
		switch {
		case emptySecret.MatchString(l):
			lines[i] = l + secret()
		case strings.HasPrefix(l, "UID="):
			lines[i] = fmt.Sprintf("UID=%d", uid)
		case strings.HasPrefix(l, "GID="):
			lines[i] = fmt.Sprintf("GID=%d", gid)
		case versionLine.MatchString(l) && version != "":
			lines[i] = "VERSION=" + version
			versionSet = true
		case strings.HasPrefix(l, "SERVER_MEM_LIMIT=") && ramMB > 0 && ramMB <= 40*1024:
			lines[i] = "SERVER_MEM_LIMIT=24g"
		}
	}
	out := strings.Join(lines, "\n")
	if version != "" && !versionSet {
		out = strings.TrimRight(out, "\n") + "\nVERSION=" + version + "\n"
	}
	return out
}

// WriteDockerEnv writes dir/.env from dir/.env.example unless a .env is already there (it is never overwritten: its secrets are the stack's).
// It reports whether it wrote one.
func WriteDockerEnv(dir string, secret func() string, uid, gid int, version string, ramMB int) (bool, error) {
	target := filepath.Join(dir, ".env")
	if _, err := os.Stat(target); err == nil {
		return false, nil
	}
	ex, err := os.ReadFile(filepath.Join(dir, ".env.example"))
	if err != nil {
		return false, fmt.Errorf("setup: .env.example is missing in %s: %w", dir, err)
	}
	return true, os.WriteFile(target, []byte(DockerEnv(string(ex), secret, uid, gid, version, ramMB)), 0o600)
}

// ComposeCommands are the two commands that bring the stack up, in order.
func ComposeCommands() [][]string {
	return [][]string{{"docker", "compose", "pull"}, {"docker", "compose", "up", "-d"}}
}
