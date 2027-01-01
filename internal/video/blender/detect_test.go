package blender

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
)

func detectFor(t *testing.T, found bool, version string) (Info, error) {
	t.Helper()
	lookPath := func(string) (string, error) {
		if !found {
			return "", fmt.Errorf("not found")
		}
		return "/usr/bin/blender", nil
	}
	fr := runner.NewFakeRunner()
	fr.Script(runner.ScriptedResult{Stdout: []byte(version)})
	return DetectWith(context.Background(), fr, lookPath)
}

func TestDetect(t *testing.T) {
	cases := []struct {
		name    string
		found   bool
		out     string
		wantErr error
		version string
	}{
		{"new", true, "Blender 5.2.3 LTS\n\tbuild date: x\n", nil, "5.2.3"},
		{"minimum", true, "Blender 4.2.0\n", nil, "4.2.0"},
		{"old", true, "Blender 4.1.1\n", ErrTooOld, "4.1.1"},
		{"missing", false, "", ErrNotInstalled, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			info, err := detectFor(t, c.found, c.out)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
			if c.version != "" && info.Version != c.version {
				t.Errorf("version = %q, want %q", info.Version, c.version)
			}
		})
	}
}

func TestDetectMissingSaysHowToInstall(t *testing.T) {
	_, err := detectFor(t, false, "")
	if err == nil || !errors.Is(err, ErrNotInstalled) || !strings.Contains(err.Error(), "install Blender") {
		t.Fatalf("err = %v", err)
	}
}

func TestDetectUnreadableVersion(t *testing.T) {
	if _, err := detectFor(t, true, "garbage"); err == nil {
		t.Fatal("an unreadable version must be an error")
	}
}

func TestParseDevices(t *testing.T) {
	out := "Blender 5.2.3\nVERITMO_DEVICE OPTIX NVIDIA GeForce RTX 5060 Ti\nVERITMO_DEVICE CUDA NVIDIA GeForce RTX 5060 Ti\nVERITMO_DEVICE CPU Intel Core Ultra 7 265\nnoise\n"
	devs := parseDevices(out)
	if len(devs) != 3 || devs[0].Type != "OPTIX" || devs[0].Name != "NVIDIA GeForce RTX 5060 Ti" || devs[2].Type != "CPU" {
		t.Fatalf("devices = %+v", devs)
	}
}

func TestDevicesPassesTheEnvironment(t *testing.T) {
	fr := runner.NewFakeRunner()
	fr.Script(runner.ScriptedResult{Stdout: []byte("VERITMO_DEVICE CPU x\n")})
	devs, err := Devices(context.Background(), fr, "/usr/bin/blender", "CUDA_VISIBLE_DEVICES=1")
	if err != nil || len(devs) != 1 {
		t.Fatalf("devs=%v err=%v", devs, err)
	}
	if c := fr.Calls()[0]; len(c.Env) != 1 || c.Env[0] != "CUDA_VISIBLE_DEVICES=1" {
		t.Errorf("env = %v", c.Env)
	}
}

// `veritmo setup` unpacks Blender in bin/blender, a folder: bin/ is on the PATH but Blender is not in it.
func TestDetectFindsTheBlenderThatSetupUnpacks(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	exe := knownPaths(runtime.GOOS)[0] // under bin/blender of the folder it runs in, whatever the system
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := extraPaths
	extraPaths = func() []string { return knownPaths(runtime.GOOS) }
	t.Cleanup(func() { extraPaths = old })
	fr := runner.NewFakeRunner()
	fr.Script(runner.ScriptedResult{Stdout: []byte("Blender 5.3.0\n")})
	info, err := DetectWith(context.Background(), fr, func(string) (string, error) { return "", fmt.Errorf("not on the PATH") })
	if err != nil || info.Version != "5.3.0" {
		t.Fatalf("%+v, %v", info, err)
	}
	if !strings.Contains(info.Path, filepath.Join("bin", "blender")) || !strings.HasSuffix(info.Path, filepath.Base(exe)) {
		t.Errorf("the path is the one in bin/blender: %q", info.Path)
	}
	if got := knownPaths("linux"); len(got) != 1 || !filepath.IsAbs(got[0]) {
		t.Errorf("an absolute path, so that the render can run it from any folder: %v", got)
	}
	if got := knownPaths("darwin"); len(got) != 2 || !strings.Contains(got[0], "Blender.app") {
		t.Errorf("a Mac: %v", got)
	}
}

// Blender that is on the disk and cannot start (a library of the system is missing) is not "not installed": it is its own error, with the path.
func TestDetectBlenderThatDoesNotStart(t *testing.T) {
	fr := runner.NewFakeRunner()
	fr.Script(runner.ScriptedResult{Err: fmt.Errorf("exit status 127 (stderr: /usr/bin/blender: error while loading shared libraries: libSM.so.6: cannot open shared object file)")})
	info, err := DetectWith(context.Background(), fr, func(string) (string, error) { return "/usr/bin/blender", nil })
	if !errors.Is(err, ErrCannotStart) || errors.Is(err, ErrNotInstalled) || info.Path != "/usr/bin/blender" || !strings.Contains(err.Error(), "libSM.so.6") {
		t.Fatalf("info %+v err %v", info, err)
	}
}
