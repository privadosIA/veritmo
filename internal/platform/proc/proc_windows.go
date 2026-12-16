//go:build windows

package proc

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// jobHandle is the job object of a tree started with Start; zero when there is none.
type jobHandle windows.Handle

// Proc is a program started with Start; job is the job object of its tree.
type Proc struct {
	Cmd *exec.Cmd
	job jobHandle
}

const (
	createNewProcessGroup  = 0x00000200
	detachedProcess        = 0x00000008
	createBreakawayFromJob = 0x01000000
	createNoWindow         = 0x08000000
	stillActive            = 259
)

func prepare(cmd *exec.Cmd) {
	// its own process group: CTRL_BREAK_EVENT can then be sent to it alone
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup}
}

func cancelKillsTheTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return killTree(uint32(cmd.Process.Pid))
	}
}

// attach puts the process in a job object that kills what is in it when the job closes: a program that starts others cannot leave them
// behind, and none outlives this program. There is a short gap between the start and the assignment (a process created suspended and
// resumed would close it, but Go does not give out the handle of the first thread): what the program starts in that instant is not in the job.
func (p *Proc) attach() {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(p.Cmd.Process.Pid))
	if err != nil {
		windows.CloseHandle(job)
		return
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		windows.CloseHandle(job)
		return
	}
	p.job = jobHandle(job)
}

func (p *Proc) close() {
	if p.job != 0 {
		windows.CloseHandle(windows.Handle(p.job)) // KILL_ON_JOB_CLOSE: what the program left running ends with it
		p.job = 0
	}
}

func (p *Proc) stop(grace time.Duration) error {
	pid := p.Cmd.Process.Pid
	// a console program takes CTRL_BREAK as the request to end; one that is not does not see it and is killed after the grace
	_ = windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(pid))
	if waitGone(pid, grace) {
		// the program ended by itself, but what it started may still run (CTRL_BREAK reaches the process group, and a child can ignore it):
		// Stop ends the whole tree, as it does where signals go to the process group
		_ = p.endJob()
		return nil
	}
	return p.kill()
}

// endJob ends whatever is left in the job object and gives the job back; it does nothing when the program has none.
func (p *Proc) endJob() error {
	if p.job == 0 {
		return nil
	}
	err := windows.TerminateJobObject(windows.Handle(p.job), 1)
	windows.CloseHandle(windows.Handle(p.job))
	p.job = 0
	return err
}

func (p *Proc) kill() error {
	if p.job != 0 {
		err := windows.TerminateJobObject(windows.Handle(p.job), 1)
		windows.CloseHandle(windows.Handle(p.job))
		p.job = 0
		return err
	}
	return killTree(uint32(p.Cmd.Process.Pid))
}

func interrupt(pid int) error {
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(pid))
}

func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup | detachedProcess, HideWindow: true}
}

// detachedGrace is how long stopPID waits before it kills. A program started with Detach has no console, so nothing can ask it to end politely: waiting the
// whole grace (20 s for a service) would only delay the kill, on every stop.
const detachedGrace = time.Second

// stopPID ends a program started with Detach. It sends no CTRL_BREAK: the program has no console to receive it, and an event addressed to a process that is not a
// group of OUR console is not dropped by Windows, it can reach the programs of our own console. That ended `veritmo setup` itself, silently and before the server
// was stopped, when it stopped the server of the install to remove it.
func stopPID(pid int, grace time.Duration) error {
	if waitGone(pid, min(grace, detachedGrace)) {
		return nil
	}
	if err := killTree(uint32(pid)); err != nil && alive(pid) {
		return err
	}
	if !waitGone(pid, time.Second) {
		return errors.New("the process did not stop")
	}
	return nil
}

func killPID(pid int) error { return killTree(uint32(pid)) }

// killTree ends the process and, first, everything that descends from it (a snapshot of the process list gives the parents).
func killTree(pid uint32) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	children := map[uint32][]uint32{}
	if err == nil {
		defer windows.CloseHandle(snap)
		var e windows.ProcessEntry32
		e.Size = uint32(unsafe.Sizeof(e))
		for ok := windows.Process32First(snap, &e); ok == nil; ok = windows.Process32Next(snap, &e) {
			children[e.ParentProcessID] = append(children[e.ParentProcessID], e.ProcessID)
		}
	}
	var first error
	for _, id := range treeToEnd(children, pid, uint32(os.Getpid())) { // never this program itself, nor what it started
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, id)
		if err != nil {
			if first == nil && id == pid && !errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
				first = err
			}
			continue
		}
		if err := windows.TerminateProcess(h, 1); err != nil && first == nil && id == pid {
			first = err
		}
		windows.CloseHandle(h)
	}
	return first
}

func alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}

var (
	psapi                = windows.NewLazySystemDLL("psapi.dll")
	procGetProcessMemory = psapi.NewProc("GetProcessMemoryInfo")
)

// processMemoryCounters is PROCESS_MEMORY_COUNTERS of psapi.h
type processMemoryCounters struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

func rss(pid int) (uint64, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h)
	c := processMemoryCounters{}
	c.Cb = uint32(unsafe.Sizeof(c))
	r, _, e := procGetProcessMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.Cb))
	if r == 0 {
		return 0, e
	}
	return uint64(c.WorkingSetSize), nil
}

func startTime(pid int) (time.Time, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return time.Time{}, err
	}
	defer windows.CloseHandle(h)
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, creation.Nanoseconds()), nil
}

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	user32                   = windows.NewLazySystemDLL("user32.dll")
	procGetConsoleProcessLst = kernel32.NewProc("GetConsoleProcessList")
	procGetConsoleWindow     = kernel32.NewProc("GetConsoleWindow")
	procShowWindow           = user32.NewProc("ShowWindow")
)

const swHide = 0

// ownsItsConsole says whether the console of this program is its own: nobody else is attached to it, which is what a program started by a double click, from
// the list of apps or from an icon has (Windows opens a console for it), and not what one started from a terminal has (the shell is attached too).
func ownsItsConsole() (hwnd uintptr, ok bool) {
	var pids [2]uint32
	n, _, _ := procGetConsoleProcessLst.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if n != 1 {
		return 0, false // none (no console) or more than one (a terminal that someone opened: it is theirs)
	}
	hwnd, _, _ = procGetConsoleWindow.Call()
	return hwnd, hwnd != 0
}

func hideOwnConsole() bool {
	hwnd, ok := ownsItsConsole()
	if !ok {
		return false
	}
	// hidden, not released: what this program starts keeps inheriting a console and does not open a window of its own each time. The console goes away when the
	// program ends.
	procShowWindow.Call(hwnd, swHide)
	return true
}

func detachApart(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup | detachedProcess | createBreakawayFromJob, HideWindow: true}
}

func prepareHidden(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup | createNoWindow, HideWindow: true}
}
