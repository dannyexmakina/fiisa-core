package fiisa

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

const hintKeyDir = "dir"

const hintKeyProgram = "program"

const waitOperation = "wait"

const stopGrace = 10 * time.Second

const outputCloseWait = 1 * time.Second

type program struct {
	path    string
	display string
}

type processInput struct {
	program    *program
	args       []string
	dir        string
	configFile string
	env        []string
	stdout     func([]byte) error
	stderr     func([]byte) error
}

type processResult struct {
	exitCode   int
	start      time.Time
	end        time.Time
	canceled   bool
	sinkError  error
	outputOpen bool
}

func resolveProgram(w *WorkDir, s *Step) (*program, *Error) {
	name := s.Run[0]
	if !hasPathSeparator(name) {
		p, err := exec.LookPath(name)
		if errors.Is(err, exec.ErrDot) {
			return nil, &Error{Code: CodeProgramFoundInRelativePathEntry, Err: errors.New(MessageProgramFoundInRelativePathEntry), Detail: DetailRelativePath(name, p), Hint: HintsFor(CodeProgramFoundInRelativePathEntry, hintKeyProgram, name)}
		}
		if err != nil {
			return nil, &Error{Code: CodeProgramNotFoundInPath, Err: errors.New(MessageProgramNotFoundInPath), Detail: name, Hint: HintsFor(CodeProgramNotFoundInPath, hintKeyProgram, name)}
		}
		return &program{path: p, display: p}, nil
	}
	p := programPath(s)
	display := w.Display(p)
	status, err := os.Stat(p)
	if err != nil {
		return nil, &Error{Code: CodeProgramNotFound, Err: errors.New(MessageProgramNotFound), Detail: display, Hint: HintsFor(CodeProgramNotFound, hintKeyProgram, display)}
	}
	if !status.Mode().IsRegular() || (runtime.GOOS != windowsOS && status.Mode().Perm()&0o111 == 0) {
		return nil, &Error{Code: CodeProgramNotExecutable, Err: errors.New(MessageProgramNotExecutable), Detail: display, Hint: HintsFor(CodeProgramNotExecutable, hintKeyProgram, display)}
	}
	return &program{path: p, display: display}, nil
}

func runProcess(w *WorkDir, input processInput, interrupt *Interrupt) (*processResult, *Error) {
	status, err := os.Stat(input.dir)
	if err != nil || !status.IsDir() {
		d := w.Display(input.dir)
		return nil, &Error{Code: CodeWorkingDirNotFound, Err: errors.New(MessageWorkingDirNotFound), Detail: d, Hint: HintsFor(CodeWorkingDirNotFound, hintKeyDir, d, hintKeyFile, input.configFile)}
	}
	stdoutReader, stdoutWriter, err := os.Pipe()
	if err != nil {
		return nil, startError(input, err)
	}
	stderrReader, stderrWriter, err := os.Pipe()
	if err != nil {
		stdoutReader.Close()
		stdoutWriter.Close()
		return nil, startError(input, err)
	}
	command := exec.Command(input.program.path, input.args...)
	command.Dir = input.dir
	command.Env = input.env
	command.Stdout = stdoutWriter
	command.Stderr = stderrWriter
	setProcessAttributes(command)
	start := time.Now()
	if err := command.Start(); err != nil {
		stdoutReader.Close()
		stdoutWriter.Close()
		stderrReader.Close()
		stderrWriter.Close()
		return nil, startError(input, err)
	}
	stdoutWriter.Close()
	stderrWriter.Close()
	group, parseError := afterStart(command)
	if parseError != nil {
		command.Process.Kill()
		command.Process.Wait()
		stdoutReader.Close()
		stderrReader.Close()
		return nil, parseError
	}
	defer group.close()

	sinkError := make(chan error, 2)
	var waitGroup sync.WaitGroup
	pump := func(r *os.File, sink func([]byte) error) {
		defer waitGroup.Done()
		defer r.Close()
		buffer := make([]byte, 32*1024)
		failed := false
		for {
			n, err := r.Read(buffer)
			if n > 0 && !failed {
				if writeError := sink(buffer[:n]); writeError != nil {
					failed = true
					sinkError <- writeError
				}
			}
			if err != nil {
				if err != io.EOF && !errors.Is(err, os.ErrClosed) {
					if !failed {
						sinkError <- err
					}
				}
				return
			}
		}
	}
	waitGroup.Add(2)
	go pump(stdoutReader, input.stdout)
	go pump(stderrReader, input.stderr)

	waitChannel := make(chan error, 1)
	var state *os.ProcessState
	go func() {
		processState, err := command.Process.Wait()
		state = processState
		waitChannel <- err
	}()

	result := &processResult{start: start}
	var waitErr error
	var killError error
	var grace <-chan time.Time
	interruptChannel := interrupt.first()
	secondChannel := interrupt.second()
loop:
	for {
		select {
		case waitErr = <-waitChannel:
			break loop
		case <-interruptChannel:
			interruptChannel = nil
			result.canceled = true
			if err := group.stop(); err != nil {
				if err := group.kill(); err != nil && killError == nil {
					killError = err
				}
			} else {
				grace = time.After(stopGrace)
			}
		case <-secondChannel:
			secondChannel = nil
			if err := group.kill(); err != nil && killError == nil {
				killError = err
			}
		case <-grace:
			grace = nil
			if err := group.kill(); err != nil && killError == nil {
				killError = err
			}
		case e := <-sinkError:
			if result.sinkError == nil {
				result.sinkError = e
				if err := group.kill(); err != nil && killError == nil {
					killError = err
				}
			}
		}
	}
	result.end = time.Now()
	if err := group.kill(); err != nil && killError == nil {
		killError = err
	}
	pumped := make(chan struct{})
	go func() {
		waitGroup.Wait()
		close(pumped)
	}()
	select {
	case <-pumped:
	case <-time.After(outputCloseWait):
		result.outputOpen = true
		stdoutReader.Close()
		stderrReader.Close()
		<-pumped
	}
	select {
	case e := <-sinkError:
		if result.sinkError == nil {
			result.sinkError = e
		}
	default:
	}
	if waitErr != nil {
		return nil, &Error{Code: CodeProcessWaitFailed, Err: errors.New(MessageProcessWaitFailed), Detail: DetailOSError(waitOperation, waitErr), Hint: HintsFor(CodeProcessWaitFailed)}
	}
	if killError != nil && !result.canceled {
		return nil, &Error{Code: CodeProcessGroupKillFailed, Err: errors.New(MessageProcessGroupKillFailed), Detail: DetailOSError(killAction, killError), Hint: HintsFor(CodeProcessGroupKillFailed)}
	}
	result.exitCode = exitCodeOf(state)
	return result, nil
}

func startError(input processInput, err error) *Error {
	return &Error{Code: CodeProcessStartFailed, Err: errors.New(MessageProcessStartFailed), Detail: DetailOSError(input.program.display, err), Hint: HintsFor(CodeProcessStartFailed, hintKeyProgram, input.program.display)}
}
