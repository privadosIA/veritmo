package paths

import (
	"errors"
	"path/filepath"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
func fixed(s string) func() (string, error)       { return func() (string, error) { return s, nil } }

func TestLinuxPathsAreTodays(t *testing.T) {
	home := fixed("/home/ana")
	if got := configBase("linux", env(nil), home, fixed("/nope")); got != filepath.Join("/home/ana", ".config") {
		t.Errorf("config base on Linux = %q", got)
	}
	if got := cacheBase("linux", env(nil), home, fixed("/nope")); got != filepath.Join("/home/ana", ".cache") {
		t.Errorf("cache base on Linux = %q", got)
	}
	if got := configBase("linux", env(map[string]string{"XDG_CONFIG_HOME": "/x/cfg"}), home, fixed("/nope")); got != "/x/cfg" {
		t.Errorf("XDG_CONFIG_HOME is honoured: %q", got)
	}
	if got := cacheBase("linux", env(map[string]string{"XDG_CACHE_HOME": "/x/cache"}), home, fixed("/nope")); got != "/x/cache" {
		t.Errorf("XDG_CACHE_HOME is honoured: %q", got)
	}
}

func TestWindowsAndMacUseTheSystemFolders(t *testing.T) {
	for _, goos := range []string{"windows", "darwin"} {
		if got := configBase(goos, env(nil), fixed("/nope"), fixed("SYS-CONFIG")); got != "SYS-CONFIG" {
			t.Errorf("%s config base = %q", goos, got)
		}
		if got := cacheBase(goos, env(nil), fixed("/nope"), fixed("SYS-CACHE")); got != "SYS-CACHE" {
			t.Errorf("%s cache base = %q", goos, got)
		}
		if got := configBase(goos, env(map[string]string{"XDG_CONFIG_HOME": "/x"}), fixed("/nope"), fixed("SYS-CONFIG")); got != "/x" {
			t.Errorf("%s: an XDG variable that is set wins: %q", goos, got)
		}
	}
}

func TestNoHomeMeansNoFolder(t *testing.T) {
	bad := func() (string, error) { return "", errors.New("no home") }
	if configBase("linux", env(nil), bad, bad) != "" || cacheBase("windows", env(nil), bad, bad) != "" {
		t.Error("without a home there is no base")
	}
}

func TestConfigIsTheFolderOfTheProgram(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got := Config(); filepath.Base(got) != "veritmo" {
		t.Errorf("Config = %q", got)
	}
}

func TestHomeConfigFileIsTheSamePlaceOnEverySystem(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "/somewhere/else")
	if got, want := HomeConfigFile("civitai-token"), filepath.Join(home, ".config", "civitai-token"); got != want {
		t.Errorf("HomeConfigFile = %q, want %q", got, want)
	}
}
