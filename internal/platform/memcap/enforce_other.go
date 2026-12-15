//go:build !linux && !darwin && !windows

package memcap

func enforce(limit uint64, args []string) (string, error) {
	return "memory cap: not available on this system", nil
}
