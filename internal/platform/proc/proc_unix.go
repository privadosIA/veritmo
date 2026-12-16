//go:build unix

package proc

import (
	"errors"
	"os/exec"
	"syscall"
	"time"
)

// Proc is a program started with Start. On Unix the process group is all it needs.
type Proc struct {
	Cmd *exec.Cmd
}

func prepare(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func cancelKillsTheTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}

func (p *Proc) attach() {}

func (p *Proc) close() {}

func (p *Proc) stop(grace time.Duration) error {
	pid := p.Cmd.Process.Pid
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	if waitGone(pid, grace) {
		return nil
	}
	return p.kill()
}

func (p *Proc) kill() error {
	pid := p.Cmd.Process.Pid
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return p.Cmd.Process.Kill()
	}
	return nil
}

func interrupt(pid int) error {
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		return syscall.Kill(pid, syscall.SIGTERM)
	}
	return nil
}

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func stopPID(pid int, grace time.Duration) error {
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	if waitGone(pid, grace) {
		return nil
	}
	_ = killPID(pid)
	if !waitGone(pid, 300*time.Millisecond) {
		return errors.New("the process did not stop")
	}
	return nil
}

func killPID(pid int) error {
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			return err
		}
	}
	return nil
}

// alive: kill(pid, 0) says whether the process exists (EPERM: it exists and is another user's); a zombie has ended.
func alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	if err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	return !zombie(pid)
}

func hideOwnConsole() bool { return false }

func detachApart(cmd *exec.Cmd) { detach(cmd) } // no job objects here: a new session is enough

func prepareHidden(cmd *exec.Cmd) { prepare(cmd) } // there are no console windows to hide here
