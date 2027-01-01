//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !windows

package tty

// isTerminal: on a system where it cannot be told, nothing is a terminal, so the key is never shown by itself.
func isTerminal(uintptr) bool { return false }
