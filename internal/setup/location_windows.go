//go:build windows

package setup

import "os"

// writableDir is whether dir is not marked read-only; Windows has no access(2) that says more than that without writing, and a folder that refuses the
// write is told when the install starts.
func writableDir(dir string) bool {
	st, err := os.Stat(dir)
	return err == nil && st.IsDir() && st.Mode().Perm()&0o200 != 0
}
