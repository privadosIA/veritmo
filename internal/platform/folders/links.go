package folders

import (
	"os"
	"path/filepath"
)

// canSymlink says whether a symbolic link to a folder can be made in dir (Windows without developer mode or without the right to, FAT and exFAT volumes
// and some network shares cannot): it makes one in a folder of its own and removes it.
func canSymlink(dir string) bool {
	if dir == "" {
		dir = "."
	}
	// an install that is not made yet: the disk it will be on is the one of the nearest folder that is there
	for {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			break
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	tmp, err := os.MkdirTemp(dir, ".link-check-*")
	if err != nil {
		return false
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	target := filepath.Join(tmp, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		return false
	}
	return os.Symlink(target, filepath.Join(tmp, "link")) == nil
}
