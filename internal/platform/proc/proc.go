// Package proc starts programs in their own process group (Unix) or job object (Windows) and ends the whole tree: the same calls on Linux,
// macOS and Windows for what the server and the commands used to do with syscall.Kill, Setpgid and Setsid, plus the questions about a
// process that used to be answered by reading /proc (is it alive, how much memory does it use, when did it start).
//
// Two ways to own a child:
//   - Prepare / Start: the child belongs to this program. Cancelling its context (exec.Cmd.Cancel) kills the whole tree, so a program that
//     starts others (Blender, dotnet, a shell) leaves none behind and the pipes they share close. On Windows the tree is a job object with
//     kill-on-close: it also dies with this program.
//   - Detach: the child outlives this program (the .NET services of the music generators). It is found again later by its PID, and
//     StopPID and KillPID end it and what it started.
package proc

import (
	"os/exec"
	"time"
)

// Pid is the process id of the program.
func (p *Proc) Pid() int { return p.Cmd.Process.Pid }

// Prepare makes the program the leader of its own group and makes cancelling its context kill the whole group (exec.Cmd.Cancel, which Go
// only accepts on a command made with exec.CommandContext). Start does the rest on Windows (the job), so a command made with
// CommandContext is Prepare'd and then Start'ed; one made with exec.Command is only Start'ed and ended with Kill or Stop.
func Prepare(cmd *exec.Cmd) {
	prepare(cmd)
	cancelKillsTheTree(cmd)
}

// Start puts cmd in its own group (Unix) or job (Windows) and starts it. Kill and Stop end the whole tree.
func Start(cmd *exec.Cmd) (*Proc, error) { return start(cmd, false) }

// StartHidden is Start for a program started by an application that has no console (the desktop app): on Windows the child gets no console window of its own
// (CREATE_NO_WINDOW), which a console program started by a program without a console would otherwise open. It is Start everywhere else. Its stop is not
// CTRL_BREAK (it has no console to receive it): ask it over HTTP, or Kill it.
func StartHidden(cmd *exec.Cmd) (*Proc, error) { return start(cmd, true) }

func start(cmd *exec.Cmd, hidden bool) (*Proc, error) {
	if hidden {
		prepareHidden(cmd)
	} else {
		prepare(cmd)
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &Proc{Cmd: cmd}
	p.attach()
	return p, nil
}

// Stop asks the tree to end (SIGTERM to the group; on Windows CTRL_BREAK to its group) and, if it is still there after grace, kills it.
func (p *Proc) Stop(grace time.Duration) error { return p.stop(grace) }

// Close lets go of what Start holds (on Windows the job object, which also ends what is still running in it). Call it when the program has
// been waited for; Kill does it too.
func (p *Proc) Close() { p.close() }

// Kill ends the whole tree now.
func (p *Proc) Kill() error { return p.kill() }

// Detach makes cmd start apart from this program: a new session on Unix, a new process group without a console on Windows. It does not put
// the child in a job, so it keeps running when this program ends. Use StopPID or KillPID to end it later.
func Detach(cmd *exec.Cmd) { detach(cmd) }

// HideOwnConsole hides the console window of this program when it is the only one using it (Windows opens one for a program started from the list of
// apps, an icon or a double click) and says whether it did. A terminal that a person opened is never touched: the shell is attached to it as well. It ends
// with the program, as any console does. Elsewhere it does nothing.
func HideOwnConsole() bool { return hideOwnConsole() }

// DetachApart is Detach for a program that must outlive this one even when this one runs inside a job object that ends what is in it (on Windows the server
// does, to cap its memory): it also asks to start outside that job. If the system refuses (a job that does not allow it) Start fails, and the caller starts it
// again with Detach: without the escape it still runs, and ends with this program.
func DetachApart(cmd *exec.Cmd) { detachApart(cmd) }

// StopPID ends a program started with Detach (and what it started): a polite request, then, after grace, the kill. It is not an
// error that it is already gone. On Windows a detached program has no console to receive the request, so the wait is one second at most,
// whatever grace says.
func StopPID(pid int, grace time.Duration) error { return stopPID(pid, grace) }

// KillPID ends the tree of a program started with Detach, now.
func KillPID(pid int) error { return killPID(pid) }

// Interrupt asks the tree of pid to end without killing it (SIGTERM to the group; CTRL_BREAK on Windows): for exec.Cmd.Cancel of a program
// that should clean up first.
func Interrupt(pid int) error { return interrupt(pid) }

// Alive says whether a process with that id is running (a process that has ended and not been reaped is not).
func Alive(pid int) bool { return alive(pid) }

// RSS is the resident memory of the process in bytes.
func RSS(pid int) (uint64, error) { return rss(pid) }

// StartTime is when the process started: it tells the process we started from another that reused its id.
func StartTime(pid int) (time.Time, error) { return startTime(pid) }

// wait polls until the process is gone or the time is up; it reports whether it is gone.
func waitGone(pid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		if !alive(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// ListenerPID is the process that listens on a TCP port of this machine: what lets an uninstall stop a server that nobody recorded (one started by hand with the
// start script). It asks the system (lsof or ss on macOS and Linux, PowerShell on Windows) and returns an error when it cannot tell.
func ListenerPID(port int) (int, error) { return listenerPID(port) }

// treeToEnd lists the processes of the tree that starts at root, the deepest first and root last, given who is whose child. The process self (the one that
// is asking) and what descends from it are left out: a program that stops a server it was started by (the page of the setup, which the server starts) must
// not end itself with it, and what it started in turn is its own. A parent id can be reused by an unrelated process, so the walk is bounded.
func treeToEnd(children map[uint32][]uint32, root, self uint32) []uint32 {
	var out []uint32
	var walk func(id uint32, depth int)
	walk = func(id uint32, depth int) {
		if id == self {
			return
		}
		if depth < 16 {
			for _, c := range children[id] {
				if c != id {
					walk(c, depth+1)
				}
			}
		}
		out = append(out, id)
	}
	walk(root, 0)
	return out
}
