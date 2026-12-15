// Package disk reads the space of the disk that holds a folder: Statfs on Linux and macOS, GetDiskFreeSpaceEx on Windows. It replaces the
// five places that called syscall.Statfs by hand, which did not build for Windows.
package disk

// Free returns the bytes available to this user and the total of the disk that holds path (a folder or a file that exists).
func Free(path string) (free, total uint64, err error) { return stat(path) }

// FreeBytes is Free without the total, for the callers that only ask whether there is room.
func FreeBytes(path string) (uint64, error) {
	free, _, err := stat(path)
	return free, err
}
