//go:build !windows

package fiisa

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

const killAction = "kill process group"

type processGroup struct {
	pgid int
}

func IgnoreSIGPIPE() {
	signal.Ignore(syscall.SIGPIPE)
}

func setProcessAttributes(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func afterStart(command *exec.Cmd) (*processGroup, *Error) {
	return &processGroup{pgid: command.Process.Pid}, nil
}

func (g *processGroup) stop() error {
	err := syscall.Kill(-g.pgid, syscall.SIGTERM)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func (g *processGroup) kill() error {
	err := syscall.Kill(-g.pgid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) || errors.Is(err, syscall.EPERM) {
		return nil
	}
	return err
}

func (g *processGroup) close() {}

func exitCodeOf(state *os.ProcessState) int {
	if waitStatus, ok := state.Sys().(syscall.WaitStatus); ok && waitStatus.Signaled() {
		return 128 + int(waitStatus.Signal())
	}
	return state.ExitCode()
}
