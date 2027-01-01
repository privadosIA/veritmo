package edition

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// These tests look at the files of the Compose stack (compose.yaml, the Dockerfile, .env.example, deploy/compose/, scripts/compose-init.sh and
// docs/COMPOSE.md).

// Every variable of .env.example is named in docs/COMPOSE.md.
func TestStackDocumentsEveryVariable(t *testing.T) {
	root := repoRoot(t)
	ex, err := os.ReadFile(filepath.Join(root, ".env.example"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(filepath.Join(root, "docs", "COMPOSE.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(ex), "\n") {
		l = strings.TrimPrefix(strings.TrimSpace(l), "#")
		name, _, ok := strings.Cut(l, "=")
		if !ok || name == "" || strings.ContainsAny(name, " \t") || name != strings.ToUpper(name) {
			continue
		}
		if !strings.Contains(string(doc), "`"+name+"`") {
			t.Errorf("docs/COMPOSE.md does not name %s", name)
		}
	}
}

// fakeDocker writes a `docker` that answers like the real one: whether it has the NVIDIA runtime is what changes.
func fakeDocker(t *testing.T, dir string, runtimes string) {
	t.Helper()
	script := "#!/bin/sh\n" +
		"case \"$1\" in\n" +
		"  --version) echo 'Docker version 29.9.3, build test' ;;\n" +
		"  info) echo 'Runtimes: " + runtimes + "' ;;\n" +
		"  compose) if [ \"$2\" = version ] && [ \"$3\" = --short ]; then echo 5.7.0; else echo 'Docker Compose version v5.7.0'; fi ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// toolDir is a folder with only the programs the script needs (never docker), so a PATH made of it finds no Docker.
func toolDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range []string{"bash", "sed", "grep", "cut", "tail", "head", "id", "od", "tr", "mkdir", "chmod", "cp", "dirname", "cat", "openssl"} {
		p, err := exec.LookPath(n)
		if err != nil {
			continue
		}
		if err := os.Symlink(p, filepath.Join(dir, n)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// stackCopy is a throwaway tree with the init script and the example environment.
func stackCopy(t *testing.T) string {
	t.Helper()
	root := repoRoot(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"scripts/compose-init.sh", ".env.example"} {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rel), b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runInit(t *testing.T, dir, path string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(filepath.Join(dir, "scripts", "compose-init.sh"), args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + path, "HOME=" + dir}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestComposeInit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("compose-init.sh is the bash script of Linux and macOS; on Windows the Compose .env is made by `veritmo setup`")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	tools := toolDir(t)

	t.Run("no docker", func(t *testing.T) {
		dir := stackCopy(t)
		out, err := runInit(t, dir, tools)
		if err == nil || !strings.Contains(out, "Docker is not installed") {
			t.Fatalf("want a refusal naming Docker, got %v: %s", err, out)
		}
		if _, err := os.Stat(filepath.Join(dir, ".env")); err == nil {
			t.Error("an .env was made although Docker is missing")
		}
	})

	t.Run("no nvidia runtime", func(t *testing.T) {
		dir := stackCopy(t)
		bin := t.TempDir()
		fakeDocker(t, bin, "runc io.containerd.runc.v2")
		out, err := runInit(t, dir, bin+":"+tools)
		if err == nil || !strings.Contains(out, "NVIDIA runtime") {
			t.Fatalf("want a refusal naming the NVIDIA runtime, got %v: %s", err, out)
		}
		if _, err := os.Stat(filepath.Join(dir, ".env")); err == nil {
			t.Error("an .env was made although the runtime is missing")
		}
		if out, err := runInit(t, dir, bin+":"+tools, "--no-gpu"); err != nil {
			t.Fatalf("--no-gpu must skip the check: %v: %s", err, out)
		}
	})

	t.Run("everything in place", func(t *testing.T) {
		dir := stackCopy(t)
		bin := t.TempDir()
		fakeDocker(t, bin, "runc nvidia")
		out, err := runInit(t, dir, bin+":"+tools)
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		env, err := os.ReadFile(filepath.Join(dir, ".env"))
		if err != nil {
			t.Fatal(err)
		}
		fi, _ := os.Stat(filepath.Join(dir, ".env"))
		if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
			t.Errorf(".env mode is %v, want 600", fi.Mode().Perm())
		}
		for _, l := range strings.Split(string(env), "\n") {
			name, val, ok := strings.Cut(l, "=")
			if ok && (strings.HasSuffix(name, "PASSWORD") || strings.HasSuffix(name, "TOKEN")) && len(val) < 32 {
				t.Errorf("%s was not generated (%q)", name, val)
			}
			if strings.HasPrefix(l, "UID=") && l == "UID=" {
				t.Error("UID is empty")
			}
		}
		for _, d := range []string{"compose-data/projects", "compose-data/install/bin", "compose-data/install/third_party", "compose-data/config"} {
			if fi, err := os.Stat(filepath.Join(dir, d)); err != nil || !fi.IsDir() {
				t.Errorf("the folder %s was not made", d)
			}
		}
		if strings.Contains(out, "compose-data/config/token") {
			t.Error("the token is read from .env now: the script must not point at a file that does not exist")
		}
		// a second run keeps the .env as it is
		if _, err := runInit(t, dir, bin+":"+tools); err != nil {
			t.Fatal(err)
		}
		again, _ := os.ReadFile(filepath.Join(dir, ".env"))
		if string(again) != string(env) {
			t.Error("a second run changed the .env")
		}
	})
}
