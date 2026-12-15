package workspace

import platdisk "veritmo/internal/platform/disk"

// FreeDiskBytes reports the bytes available to unprivileged users on the filesystem holding dir.
func FreeDiskBytes(dir string) (uint64, error) { return platdisk.FreeBytes(dir) }
