//go:build windows

package folders

import (
	"os"
	"os/exec"
)

// makeLink makes a symbolic link, and where Windows does not allow it to this person, a junction (a link to a folder that needs no right and works for
// local volumes).
func makeLink(target, local string) error {
	if err := os.Symlink(target, local); err == nil {
		return nil
	}
	if fi, err := os.Stat(target); err == nil && fi.IsDir() {
		return exec.Command("cmd", "/c", "mklink", "/J", local, target).Run()
	}
	return os.Symlink(target, local)
}
