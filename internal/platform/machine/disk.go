package machine

import (
	"os"
	"path/filepath"

	"veritmo/internal/platform/disk"
)

// FreeDisk is the free and the total space, in bytes, of the disk that holds path. The folder an install will go to usually does not exist
// yet, so it is the nearest folder above it that exists which is asked (the same disk the new folder will be on).
func FreeDisk(path string) (free, total uint64, err error) {
	return disk.Free(nearestExisting(path))
}

func nearestExisting(path string) string {
	p, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}
