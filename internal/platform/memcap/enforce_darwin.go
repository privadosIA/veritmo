//go:build darwin

package memcap

// macOS has no hard memory limit for a process tree (setrlimit RLIMIT_AS is not enforced there): the flag is accepted and says so.
func enforce(limit uint64, args []string) (string, error) {
	return "memory cap: macOS has no way to enforce one (" + Size(limit) + " was asked); the server only warns when memory runs low", nil
}
