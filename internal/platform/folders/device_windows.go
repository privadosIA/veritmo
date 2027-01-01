//go:build windows

package folders

import (
	"path/filepath"
	"runtime"
	"strings"
)

const runtimeGOOS = runtime.GOOS

// deviceOf names the volume that holds p by its drive or its network share: two folders on one drive are on one disk.
func deviceOf(p string) (uint64, bool) {
	v := strings.ToLower(filepath.VolumeName(p))
	if v == "" {
		return 0, false
	}
	var h uint64 = 1469598103934665603
	for i := 0; i < len(v); i++ {
		h = (h ^ uint64(v[i])) * 1099511628211
	}
	return h, true
}
