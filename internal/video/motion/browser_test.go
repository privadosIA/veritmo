package motion

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeBrowser writes an executable that prints a Chrome-like version line.
func fakeBrowser(t *testing.T, dir, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("this test writes a POSIX shell script as a fake program, which Windows cannot run; it runs on Linux and macOS")
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho 'Google Chrome 126.0.6478.55'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFindPrefersTheStableNameInPATH(t *testing.T) {
	dir := t.TempDir()
	fakeBrowser(t, dir, "chromium")
	want := fakeBrowser(t, dir, "google-chrome-stable")
	t.Setenv("PATH", dir)
	b, err := Find("")
	if err != nil {
		t.Fatal(err)
	}
	if b.Path != want || b.Version != "126.0.6478.55" {
		t.Fatalf("got %+v, want %s 126.0.6478.55", b, want)
	}
}

func TestFindFallsBackThroughTheNames(t *testing.T) {
	dir := t.TempDir()
	want := fakeBrowser(t, dir, "chromium-browser")
	t.Setenv("PATH", dir)
	b, err := Find("")
	if err != nil || b.Path != want {
		t.Fatalf("got %+v, %v", b, err)
	}
}

func TestConfiguredPathWins(t *testing.T) {
	dir := t.TempDir()
	fakeBrowser(t, dir, "google-chrome-stable")
	mine := fakeBrowser(t, t.TempDir(), "my-chrome")
	t.Setenv("PATH", dir)
	b, err := Find(mine)
	if err != nil || b.Path != mine {
		t.Fatalf("got %+v, %v", b, err)
	}
}

func TestInvalidConfiguredPathIsReported(t *testing.T) {
	dir := t.TempDir()
	fakeBrowser(t, dir, "google-chrome-stable")
	t.Setenv("PATH", dir)
	if _, err := Find(filepath.Join(dir, "missing")); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("an invalid path must be an error naming it, got %v", err)
	}
}

func TestNoBrowser(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	was := extraPaths
	extraPaths = func() []string { return nil } // a Chrome installed in /Applications or Program Files must not count
	t.Cleanup(func() { extraPaths = was })
	_, err := Find("")
	if !errors.Is(err, ErrNoBrowser) || !strings.Contains(err.Error(), "Settings") {
		t.Fatalf("got %v", err)
	}
}

func TestKnownBrowserPaths(t *testing.T) {
	env := func(k string) string {
		return map[string]string{"ProgramFiles": `C:\Program Files`, "LocalAppData": `C:\Users\ana\AppData\Local`}[k]
	}
	win := knownPaths("windows", env)
	wantSuffix := filepath.Join("chrome-for-testing", "chrome-win64", "chrome.exe")
	if len(win) == 0 || !strings.HasSuffix(win[0], wantSuffix) {
		t.Errorf("Windows looks first at the Chrome for Testing of bin/: %v", win)
	}
	found := false
	for _, p := range win {
		if strings.HasSuffix(p, filepath.Join("Google", "Chrome", "Application", "chrome.exe")) && strings.Contains(p, "Program Files") {
			found = true
		}
	}
	if !found {
		t.Errorf("Windows also looks at Google Chrome in Program Files: %v", win)
	}
	if mac := knownPaths("darwin", env); len(mac) < 2 || !strings.Contains(strings.Join(mac, "|"), "/Applications/Google Chrome.app") {
		t.Errorf("macOS looks at /Applications: %v", mac)
	}
	// Linux finds the browsers of its package manager on the PATH; the Chrome for Testing that `veritmo setup` unpacks has no launcher there, so its own folder is looked in
	if lin := knownPaths("linux", env); len(lin) != 1 || !strings.HasSuffix(lin[0], filepath.Join("bin", "chrome-for-testing", "chrome-linux64", "chrome")) || !filepath.IsAbs(lin[0]) {
		t.Errorf("Linux looks in the folder of the Chrome for Testing of setup and nowhere else: %v", lin)
	}
}
