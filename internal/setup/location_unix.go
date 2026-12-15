//go:build unix

package setup

import "syscall"

// writableDir asks the system whether the person can write in dir (access(2)), without writing anything.
func writableDir(dir string) bool { return syscall.Access(dir, 2) == nil }
