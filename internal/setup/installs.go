package setup

// installs.go: the installs of this machine. Each one has its own record inside its folder; this list, in the user's configuration folder, only says where
// to look, so that a person who installed in two folders is offered both when removing, not just the one the page opened on. A folder whose record is gone
// (it was removed, or deleted by hand) leaves the list the next time it is read.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// installsFile is where the list is kept (a variable so that the tests use their own).
var installsFile = func() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "veritmo", "installs.json")
}

var installsMu sync.Mutex

func readInstalls() []string {
	b, err := os.ReadFile(installsFile())
	if err != nil {
		return nil
	}
	var dirs []string
	if json.Unmarshal(b, &dirs) != nil {
		return nil
	}
	return dirs
}

func writeInstalls(dirs []string) {
	sort.Strings(dirs)
	b, err := json.MarshalIndent(dirs, "", "  ")
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(installsFile()), 0o755) != nil {
		return
	}
	_ = os.WriteFile(installsFile(), append(b, '\n'), 0o644)
}

// registerInstall adds dir to the list (best effort: a list that cannot be written only means the other installs are not offered).
func registerInstall(dir string) {
	installsMu.Lock()
	defer installsMu.Unlock()
	dir = cleanDir(dir)
	dirs := readInstalls()
	for _, d := range dirs {
		if d == dir {
			return
		}
	}
	writeInstalls(append(dirs, dir))
}

// KnownInstalls lists the folders of the list that still hold a record, and drops from it the ones that do not.
func KnownInstalls() []string {
	installsMu.Lock()
	defer installsMu.Unlock()
	var alive []string
	all := readInstalls()
	for _, d := range all {
		if _, ok := LoadRecord(d); ok {
			alive = append(alive, d)
		}
	}
	if len(alive) != len(all) {
		writeInstalls(append([]string{}, alive...))
	}
	return alive
}
