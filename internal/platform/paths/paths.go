// Package paths says where the program keeps its configuration and its caches on each system, so no code writes "~/.config" by hand:
//
//   - Linux: what it has always been, $XDG_CONFIG_HOME or ~/.config and $XDG_CACHE_HOME or ~/.cache;
//   - Windows: %AppData% and %LocalAppData% (os.UserConfigDir, os.UserCacheDir);
//   - macOS: ~/Library/Application Support and ~/Library/Caches (the same).
//
// An XDG_* variable that is set is honoured on every system. The folder of the program inside the base is veritmo (legacyname moves the one
// of the project's former name).
package paths

import (
	"os"
	"path/filepath"
	"runtime"

	"veritmo/internal/platform/legacyname"
)

// ConfigBase is the folder that holds the configuration folders of the programs.
func ConfigBase() string {
	return configBase(runtime.GOOS, os.Getenv, os.UserHomeDir, os.UserConfigDir)
}

// CacheBase is the folder that holds the cache folders of the programs.
func CacheBase() string { return cacheBase(runtime.GOOS, os.Getenv, os.UserHomeDir, os.UserCacheDir) }

// Config is the configuration folder of the program (the one that holds the token and settings.json).
func Config() string {
	if b := ConfigBase(); b != "" {
		return legacyname.Dir(b)
	}
	return ""
}

// Cache is the cache folder of the program.
func Cache() string {
	if b := CacheBase(); b != "" {
		return legacyname.Dir(b)
	}
	return ""
}

// HomeConfigFile is a file that the user writes by hand and the documentation places in ~/.config (the Civitai key, ~/.config/civitai-token), as
// other tools do for their own (Hugging Face keeps its token in ~/.cache/huggingface on every system): the same place on Linux, macOS and
// Windows, whatever XDG_CONFIG_HOME says. Empty when there is no home directory.
func HomeConfigFile(name string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", name)
}

func configBase(goos string, getenv func(string) string, home, userConfig func() (string, error)) string {
	if v := getenv("XDG_CONFIG_HOME"); v != "" {
		return v
	}
	if goos == "linux" {
		h, err := home()
		if err != nil {
			return ""
		}
		return filepath.Join(h, ".config")
	}
	d, err := userConfig()
	if err != nil {
		return ""
	}
	return d
}

func cacheBase(goos string, getenv func(string) string, home, userCache func() (string, error)) string {
	if v := getenv("XDG_CACHE_HOME"); v != "" {
		return v
	}
	if goos == "linux" {
		h, err := home()
		if err != nil {
			return ""
		}
		return filepath.Join(h, ".cache")
	}
	d, err := userCache()
	if err != nil {
		return ""
	}
	return d
}
