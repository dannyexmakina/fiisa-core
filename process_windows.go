//go:build windows

package fiisa

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var ntResumeProcess = windows.NewLazySystemDLL(ntdllName).NewProc(ntResumeProcessName)

const assignProcessToJobObjectOperation = "AssignProcessToJobObject"

const createJobObjectOperation = "CreateJobObject"

const ntResumeProcessName = "NtResumeProcess"

const ntdllName = "ntdll.dll"

const openProcessOperation = "OpenProcess"

const setInformationJobObjectOperation = "SetInformationJobObject"

const killAction = "TerminateJobObject"

type processGroup struct {
	pid uint32
	job windows.Handle
}

func IgnoreSIGPIPE() {}

func setProcessAttributes(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_SUSPENDED}
}

func afterStart(command *exec.Cmd) (*processGroup, *Error) {
	pid := uint32(command.Process.Pid)
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, &Error{Code: CodeProcessGroupCreateFailed, Err: errors.New(MessageProcessGroupCreateFailed), Detail: DetailOSError(createJobObjectOperation, err), Hint: HintsFor(CodeProcessGroupCreateFailed)}
	}
	status := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	status.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&status)), uint32(unsafe.Sizeof(status))); err != nil {
		windows.CloseHandle(job)
		return nil, &Error{Code: CodeProcessGroupCreateFailed, Err: errors.New(MessageProcessGroupCreateFailed), Detail: DetailOSError(setInformationJobObjectOperation, err), Hint: HintsFor(CodeProcessGroupCreateFailed)}
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, pid)
	if err != nil {
		windows.CloseHandle(job)
		return nil, &Error{Code: CodeProcessGroupAssignFailed, Err: errors.New(MessageProcessGroupAssignFailed), Detail: DetailOSError(openProcessOperation, err), Hint: HintsFor(CodeProcessGroupAssignFailed)}
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		windows.CloseHandle(job)
		return nil, &Error{Code: CodeProcessGroupAssignFailed, Err: errors.New(MessageProcessGroupAssignFailed), Detail: DetailOSError(assignProcessToJobObjectOperation, err), Hint: HintsFor(CodeProcessGroupAssignFailed)}
	}
	if r, _, _ := ntResumeProcess.Call(uintptr(h)); r != 0 {
		windows.TerminateJobObject(job, 1)
		windows.CloseHandle(job)
		return nil, &Error{Code: CodeProcessResumeFailed, Err: errors.New(MessageProcessResumeFailed), Detail: DetailOSError(ntResumeProcessName, windows.NTStatus(r)), Hint: HintsFor(CodeProcessResumeFailed)}
	}
	return &processGroup{pid: pid, job: job}, nil
}

func (g *processGroup) stop() error {
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, g.pid)
}

func (g *processGroup) kill() error {
	if g.job == 0 {
		return nil
	}
	err := windows.TerminateJobObject(g.job, 1)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return nil
	}
	return err
}

func (g *processGroup) close() {
	if g.job != 0 {
		windows.CloseHandle(g.job)
		g.job = 0
	}
}

func exitCodeOf(state *os.ProcessState) int {
	return state.ExitCode()
}
