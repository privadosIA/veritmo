//go:build !windows

package folders

import (
	"os"
	"runtime"
	"syscall"
)

const runtimeGOOS = runtime.GOOS

// deviceOf names the disk that holds p, so that two folders on one disk are known.
func deviceOf(p string) (uint64, bool) {
	fi, err := os.Stat(p)
	if err != nil {
		return 0, false
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Dev), true
	}
	return 0, false
}
