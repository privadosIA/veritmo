//go:build linux

package modelindex

import (
	"runtime"
	"syscall"
)

// idlePriority lowers the priority of the thread the index runs on, so that hashing a models folder does not slow down what the person is doing. The thread
// stays locked to the goroutine for as long as it runs.
func idlePriority() {
	runtime.LockOSThread()
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, syscall.Gettid(), 19)
}
