//go:build windows

package memcap

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// enforce puts this process in a job object with a memory limit for the whole job and kill-on-close: the programs it starts join the job (a
// process in a job starts in it, and the jobs that internal/platform/proc makes for each child nest under this one since Windows 8), so the
// limit counts them all and one that goes over fails its allocation. Breakaway is allowed: what has to outlive the server (the page of the setup that
// the dashboard opens, the helper that removes the install once the server has stopped) asks for it with proc.DetachApart, or it would die with the job.
func enforce(limit uint64, args []string) (string, error) {
	job, err := newLimitedJob(limit)
	if err != nil {
		return "", err
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		windows.CloseHandle(job)
		return "", fmt.Errorf("memory cap: %w", err) // this program may already be in a job that does not allow it
	}
	// the handle stays open for as long as the program runs: closing it would end the job
	return "memory cap: " + Size(limit) + " for the server and everything it starts", nil
}

// newLimitedJob makes a job object whose processes together may not commit more than limit bytes, and that ends them when it closes.
func newLimitedJob(limit uint64) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("memory cap: %w", err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_JOB_MEMORY | windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	info.JobMemoryLimit = uintptr(limit)
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, fmt.Errorf("memory cap: %w", err)
	}
	return job, nil
}
