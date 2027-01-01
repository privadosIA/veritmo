// Package motion renders animated HTML pages to video with a headless Chrome or
// Chromium, frame by frame, and holds what writes and checks those pages. It is
// the source of the motion-graphics scenes and the transparent overlays.
package motion

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"veritmo/internal/platform/bin"
)

// ErrNoBrowser means neither the configured path nor the PATH holds Chrome or Chromium.
var ErrNoBrowser = errors.New("no Chrome or Chromium found")

// Names are the executables looked up in the PATH, in order.
var Names = []string{"google-chrome-stable", "google-chrome", "chromium", "chromium-browser"}

// InstallHint tells a user without a browser what to do.
var InstallHint = InstallHintFor(runtime.GOOS)

// InstallHintFor is InstallHint for an operating system (runtime.GOOS).
func InstallHintFor(goos string) string {
	if goos == "windows" || goos == "darwin" {
		return "install Google Chrome (or run `veritmo setup` and choose Manage → Add features), or set its path in Settings"
	}
	return "install Google Chrome or Chromium with your system package manager, or set its path in Settings"
}

// Browser is a Chrome or Chromium found on this machine.
type Browser struct {
	Path    string
	Version string
}

// Find returns the browser to use: the file at configured when it is set (an
// invalid path is an error, not a silent fallback), else the first of Names in
// the PATH. The version is asked from the browser, best effort.
func Find(configured string) (Browser, error) {
	if p := strings.TrimSpace(configured); p != "" {
		if !bin.IsExecutable(p) {
			return Browser{}, fmt.Errorf("the browser path %q is not an executable file", p)
		}
		return Browser{Path: p, Version: versionOf(p)}, nil
	}
	names := Names
	if runtime.GOOS == "windows" {
		names = append(append([]string{}, Names...), "chrome") // chrome.exe of a Google Chrome that put itself on the PATH
	}
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			if abs, err := filepath.Abs(p); err == nil {
				p = abs
			}
			return Browser{Path: p, Version: versionOf(p)}, nil
		}
	}
	for _, p := range extraPaths() {
		if bin.IsExecutable(p) {
			return Browser{Path: p, Version: versionOf(p)}, nil
		}
	}
	return Browser{}, fmt.Errorf("%w: %s", ErrNoBrowser, InstallHint)
}

// extraPaths is where Find looks after the PATH (a variable so that a test can say there is no browser at all).
var extraPaths = func() []string {
	if flag.Lookup("test.v") != nil {
		return nil // a test must not open the Chrome of whoever runs it: it skips when the PATH has none
	}
	return knownPaths(runtime.GOOS, os.Getenv)
}

// knownPaths are the places a browser is when it is not on the PATH: the Chrome for Testing that scripts/get-chrome.sh and the installer put
// in bin/chrome-for-testing (its chrome.exe on Windows), and where the system's installers put Google Chrome. On Linux `veritmo setup` unpacks the
// Chrome for Testing there and makes no launcher on the PATH (scripts/get-chrome.sh makes bin/chromium), so it is looked for in its own folder.
func knownPaths(goos string, getenv func(string) string) []string {
	bundled := filepath.Join("bin", "chrome-for-testing")
	var out []string
	if abs, err := filepath.Abs(bundled); err == nil {
		bundled = abs
	}
	switch goos {
	case "linux":
		out = append(out, filepath.Join(bundled, "chrome-linux64", "chrome"))
	case "windows":
		out = append(out, filepath.Join(bundled, "chrome-win64", "chrome.exe"))
		for _, root := range []string{getenv("ProgramFiles"), getenv("ProgramFiles(x86)"), getenv("LocalAppData")} {
			if root != "" {
				out = append(out, filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"))
			}
		}
	case "darwin":
		out = append(out,
			filepath.Join(bundled, "chrome-mac-arm64", "Google Chrome for Testing.app", "Contents", "MacOS", "Google Chrome for Testing"),
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium")
	}
	return out
}

var versionRe = regexp.MustCompile(`\d+(\.\d+){1,3}`)

// versionOf asks the browser for its version: the number, or "" when it will not say.
func versionOf(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return ""
	}
	return versionRe.FindString(string(out))
}
