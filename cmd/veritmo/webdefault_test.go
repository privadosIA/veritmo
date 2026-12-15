package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeRelease(t *testing.T, withIndex bool) (exe, dashboard string) {
	t.Helper()
	root := t.TempDir()
	exe = filepath.Join(root, "veritmo")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	dashboard = filepath.Join(root, "web", "dashboard-full")
	if err := os.MkdirAll(dashboard, 0o755); err != nil {
		t.Fatal(err)
	}
	if withIndex {
		if err := os.WriteFile(filepath.Join(dashboard, "index.html"), []byte("<html></html>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return exe, dashboard
}

func TestBundledWebDirIsTheDashboardNextToTheBinary(t *testing.T) {
	exe, dashboard := fakeRelease(t, true)
	want, _ := filepath.EvalSymlinks(dashboard) // on macOS the temp folder is itself a link (/var -> /private/var)
	if got := bundledWebDir(exe); got != want {
		t.Errorf("bundledWebDir = %q, want %q", got, want)
	}
}

func TestBundledWebDirFollowsALinkToTheBinary(t *testing.T) {
	exe, dashboard := fakeRelease(t, true)
	link := filepath.Join(t.TempDir(), "veritmo")
	if err := os.Symlink(exe, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	want, _ := filepath.EvalSymlinks(dashboard) // on macOS the temp folder is itself a link (/var -> /private/var)
	if got := bundledWebDir(link); got != want {
		t.Errorf("through a link: %q, want %q", got, want)
	}
}

func TestBundledWebDirIsEmptyWithoutAnIndex(t *testing.T) {
	exe, _ := fakeRelease(t, false)
	if got := bundledWebDir(exe); got != "" {
		t.Errorf("a folder without index.html is not a front end: %q", got)
	}
	if got := bundledWebDir(filepath.Join(t.TempDir(), "veritmo")); got != "" {
		t.Errorf("no web/ next to the binary: %q", got)
	}
	if got := bundledWebDir(""); got != "" {
		t.Errorf("no binary path: %q", got)
	}
}

func TestReleaseFrontEndLeavesTheDashboardOutWithNoWeb(t *testing.T) {
	exe, dashboard := fakeRelease(t, true)
	want, _ := filepath.EvalSymlinks(dashboard)
	if got := releaseFrontEnd(exe, false); got != want {
		t.Errorf("without --no-web it is the dashboard next to the program: %q, want %q", got, want)
	}
	if got := releaseFrontEnd(exe, true); got != "" {
		t.Errorf("with --no-web the dashboard next to the program is not served: %q", got)
	}
}

func TestServe_NoWebIsInTheUsageAndWebDirStillWins(t *testing.T) {
	t.Setenv("VERITMO_TOKEN", "")
	t.Setenv("VERITMO_WEB_DIR", "")
	var out, errb bytes.Buffer
	runServe([]string{"-h"}, &out, &errb)
	if !strings.Contains(errb.String(), "-no-web") {
		t.Errorf("the usage does not list --no-web: %q", errb.String())
	}
	// an explicit folder is a decision of the person: it is checked as ever, with or without --no-web
	missing := filepath.Join(t.TempDir(), "nothing")
	var o, e bytes.Buffer
	if code := runServe([]string{"--no-web", "--web-dir", missing, "--projects-dir", t.TempDir(), "--db", t.TempDir() + "/o.db"}, &o, &e); code != 2 || !strings.Contains(e.String(), missing) {
		t.Errorf("--web-dir is still read: %d %s", code, e.String())
	}
}
