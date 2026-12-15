package setup

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStartScriptLinuxAndMacos(t *testing.T) {
	name, got := StartScript("linux", "/home/ana/veritmo", "/opt/veritmo/veritmo", false)
	want := "#!/bin/sh\n# Written by `veritmo setup`: starts the server of this install.\ncd '/home/ana/veritmo' || exit 1\n" +
		"'/opt/veritmo/veritmo' data migrate --db .orchestrator/orchestrator.db || exit 1\n" +
		"exec '/opt/veritmo/veritmo' serve --projects-dir projects --models-dir models --db .orchestrator/orchestrator.db\n"
	if name != "start-veritmo.sh" || got != want {
		t.Errorf("name %q\n%s", name, got)
	}
	// a folder with a quote in its name does not break the script
	_, q := StartScript("macos", "/Users/o'neil/Veritmo", "/Applications/veritmo", false)
	if !strings.Contains(q, `cd '/Users/o'\''neil/Veritmo' || exit 1`) {
		t.Errorf("quoting: %s", q)
	}
}

func TestStartScriptWindows(t *testing.T) {
	name, got := StartScript("windows", `C:\Users\Ana\Veritmo`, `C:\Program Files\Veritmo\veritmo.exe`, false)
	want := "@echo off\r\ncd /d \"C:\\Users\\Ana\\Veritmo\"\r\n\"C:\\Program Files\\Veritmo\\veritmo.exe\" data migrate --db .orchestrator\\orchestrator.db || exit /b 1\r\n" +
		"\"C:\\Program Files\\Veritmo\\veritmo.exe\" serve --projects-dir projects --models-dir models --db .orchestrator\\orchestrator.db\r\n"
	if name != "start-veritmo.cmd" || got != want {
		t.Errorf("name %q\n%q", name, got)
	}
}

func TestWriteNativeMakesTheFoldersAndTheScript(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "veritmo")
	script, err := WriteNative(dir, "linux", "/opt/veritmo")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range NativeFolders {
		if fi, err := os.Stat(filepath.Join(dir, f)); err != nil || !fi.IsDir() {
			t.Errorf("folder %s: %v", f, err)
		}
	}
	fi, err := os.Stat(script)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("the script is executable: %v", fi.Mode())
	}
	if _, err := WriteNative("", "linux", "x"); err == nil {
		t.Error("no folder, no install")
	}
}

const example = `# comment
MYSQL_ROOT_PASSWORD=
VERITMO_TOKEN=
REDIS_PASSWORD=
KEEP_ME=already
UID=1000
GID=1000
#VERSION=
SERVER_MEM_LIMIT=48g
BIND=127.0.0.1
`

func counter() func() string {
	n := 0
	return func() string { n++; return "secret" + string(rune('0'+n)) }
}

func TestDockerEnvFollowsComposeInit(t *testing.T) {
	got := DockerEnv(example, counter(), 1234, 5678, "0.1.0", 32*1024)
	want := `# comment
MYSQL_ROOT_PASSWORD=secret1
VERITMO_TOKEN=secret2
REDIS_PASSWORD=secret3
KEEP_ME=already
UID=1234
GID=5678
VERSION=0.1.0
SERVER_MEM_LIMIT=24g
BIND=127.0.0.1
`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDockerEnvLeavesTheMemoryCapAboveFortyGiBAndTheVersionUnsetOutsideARelease(t *testing.T) {
	got := DockerEnv(example, counter(), 1000, 1000, "", 64*1024)
	if !strings.Contains(got, "SERVER_MEM_LIMIT=48g") {
		t.Errorf("64 GiB keeps the default cap:\n%s", got)
	}
	if !strings.Contains(got, "#VERSION=\n") {
		t.Errorf("not a release: VERSION stays commented:\n%s", got)
	}
	if got := DockerEnv(example, counter(), 1, 1, "", 0); !strings.Contains(got, "SERVER_MEM_LIMIT=48g") {
		t.Error("RAM unknown: the cap is left as it is")
	}
	// exactly 40 GiB is "40 or less"
	if got := DockerEnv(example, counter(), 1, 1, "", 40*1024); !strings.Contains(got, "SERVER_MEM_LIMIT=24g") {
		t.Error("40 GiB gets the 24g cap")
	}
}

func TestDockerEnvAddsVersionWhenTheExampleHasNone(t *testing.T) {
	got := DockerEnv("A=1\nVERITMO_TOKEN=\n", counter(), 1, 1, "0.2.0", 0)
	if !strings.HasSuffix(got, "VERSION=0.2.0\n") {
		t.Errorf("no VERSION line in the example: %q", got)
	}
}

func TestWriteDockerEnvNeverOverwritesAnExistingOne(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env.example"), []byte(example), 0o644)
	wrote, err := WriteDockerEnv(dir, counter(), 1, 1, "", 0)
	if err != nil || !wrote {
		t.Fatalf("first: %v %v", wrote, err)
	}
	if fi, _ := os.Stat(filepath.Join(dir, ".env")); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf(".env is private: %v", fi.Mode())
	}
	os.WriteFile(filepath.Join(dir, ".env"), []byte("MINE=1\n"), 0o600)
	wrote, err = WriteDockerEnv(dir, counter(), 1, 1, "", 0)
	if err != nil || wrote {
		t.Errorf("an existing .env is kept: %v %v", wrote, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ".env")); string(b) != "MINE=1\n" {
		t.Errorf("its secrets are the stack's: %q", b)
	}
	if _, err := WriteDockerEnv(t.TempDir(), counter(), 1, 1, "", 0); err == nil {
		t.Error("without .env.example there is nothing to start from")
	}
}

func TestComposeCommands(t *testing.T) {
	c := ComposeCommands()
	if len(c) != 2 || strings.Join(c[1], " ") != "docker compose up -d" {
		t.Errorf("%v", c)
	}
}
