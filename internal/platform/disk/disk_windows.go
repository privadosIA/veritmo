//go:build windows

package disk

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func stat(path string) (free, total uint64, err error) {
	// GetDiskFreeSpaceEx takes a directory: for a file (which exists, or there is no disk to read) it asks for the folder that holds it
	if fi, serr := os.Stat(path); serr == nil && !fi.IsDir() {
		path = filepath.Dir(path)
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	var avail, tot, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &tot, &totalFree); err != nil {
		return 0, 0, err
	}
	return avail, tot, nil
}
