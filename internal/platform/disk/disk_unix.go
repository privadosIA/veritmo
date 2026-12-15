//go:build unix

package disk

import "syscall"

func stat(path string) (free, total uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	// the field types differ between Linux and macOS (int64, uint32, uint64): they are all counts, never negative
	bsize := uint64(st.Bsize)
	return uint64(st.Bavail) * bsize, uint64(st.Blocks) * bsize, nil
}
