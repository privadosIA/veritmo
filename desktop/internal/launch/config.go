package launch

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// the app keeps, in its own configuration folder, which install folder it used last: the person may have chosen another than the default in the setup.
type config struct {
	InstallDir string `json:"install_dir"`
}

// ConfigPath is the app's configuration file under root (the user's configuration folder).
func ConfigPath(root string) string { return filepath.Join(root, "Veritmo Desktop", "config.json") }

// InstallDir is the folder the app manages: the one it used last when that still holds an install, else the one the setup proposes.
func InstallDir(root string) string {
	if b, err := os.ReadFile(ConfigPath(root)); err == nil {
		var c config
		if json.Unmarshal(b, &c) == nil && Installed(c.InstallDir) {
			return c.InstallDir
		}
	}
	return DefaultDir()
}

// RememberInstallDir writes the folder the app used last. It is best effort: without it the next launch looks in the default folder.
func RememberInstallDir(root, dir string) {
	p := ConfigPath(root)
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	b, _ := json.Marshal(config{InstallDir: dir})
	_ = os.WriteFile(p, b, 0o644)
}
