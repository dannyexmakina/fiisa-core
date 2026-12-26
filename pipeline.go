package fiisa

import (
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	yaml "go.yaml.in/yaml/v4"
)

const channelCode = "code"

const envStepName = "STEP_NAME"

const envStepRoot = "STEP_ROOT"

const eventRunFinished = "run_finished"

const eventRunStarted = "run_started"

const hintKeyName = "name"

const hintKeyPattern = "pattern"

const hintKeyPreviousStep = "previous step"

const hintKeyStep = "step"

const reasonEventLogWrite = "cannot write the event log"

const stateRunning = "running"

const versionFileName = "version"

type Interrupt struct {
	mutex sync.Mutex
	n     int
	c1    chan struct{}
	c2    chan struct{}
}

type previousReference struct {
	name     string
	isPrerun bool
	dir      string
}

type stepResult struct {
	state                string
	err                  *Error
	footprint            string
	started              bool
	exited               bool
	exitCode             int
	workDir              string
	durationMilliseconds int64
}

type pipeline struct {
	d         *Config
	w         *WorkDir
	terminal  *Terminal
	log       *eventLog
	steps     []*Step
	interrupt *Interrupt
}

func NewInterrupt() *Interrupt {
	return &Interrupt{c1: make(chan struct{}), c2: make(chan struct{})}
}

func (s *Interrupt) Interrupted() bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.n > 0
}

func WatchSignals(interrupt *Interrupt) {
	channel := make(chan os.Signal, 4)
	signal.Notify(channel, os.Interrupt, syscall.SIGTERM)
	go func() {
		for range channel {
			interrupt.signal()
		}
	}()
}

func SelectSteps(d *Config, names []string) ([]*Step, *Error) {
	if len(names) == 0 {
		return d.Steps, nil
	}
	for _, n := range names {
		if _, ok := d.StepByName(n); !ok {
			return nil, stepNotFound(n)
		}
	}
	for i, n := range names {
		for _, m := range names[:i] {
			if n == m {
				return nil, &Error{Code: CodeDuplicateStepArgument, Err: errors.New(MessageDuplicateStepArgument), Detail: n, Hint: HintsFor(CodeDuplicateStepArgument, hintKeyStep, n)}
			}
		}
	}
	var out []*Step
	for _, s := range d.Steps {
		if ContainsString(names, s.Name) {
			out = append(out, s)
		}
	}
	return out, nil
}

func Run(d *Config, dir string, args []string, terminal *Terminal, interrupt *Interrupt) *Error {
	steps, e := checkRun(d, args)
	if e != nil {
		return e
	}
	return runPipeline(d, dir, steps, terminal, interrupt)
}

func (s *Interrupt) signal() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.n++
	switch s.n {
	case 1:
		close(s.c1)
	case 2:
		close(s.c2)
	}
}

func (s *Interrupt) first() <-chan struct{} { return s.c1 }

func (s *Interrupt) second() <-chan struct{} { return s.c2 }

func (p *previousReference) file(kind string) string { return filepath.Join(p.dir, kind) }

func stepNotFound(name string) *Error {
	return &Error{Code: CodeStepNotFound, Err: errors.New(MessageStepNotFound), Detail: name, Hint: HintsFor(CodeStepNotFound)}
}

func checkRun(d *Config, args []string) ([]*Step, *Error) {
	steps, e := SelectSteps(d, args)
	if e != nil {
		return nil, e
	}
	if len(d.Prerun) == 0 && len(steps) > 0 {
		for _, a := range steps[0].Args {
			if IsPreviousReference(a) {
				return nil, &Error{Code: CodePreviousStepNotSpecified, Err: errors.New(MessagePreviousStepNotSpecified), Detail: DetailPreviousReference(steps[0].Name, a), Hint: HintsFor(CodePreviousStepNotSpecified, hintKeyStep, steps[0].Name)}
			}
		}
	}
	return steps, nil
}

func runPipeline(d *Config, dir string, steps []*Step, terminal *Terminal, interrupt *Interrupt) *Error {
	if interrupt.Interrupted() {
		return InterruptedError()
	}
	cacheRoot, e := CacheRoot(d, dir)
	if e != nil {
		return e
	}
	w := NewWorkDir(d, cacheRoot)
	lock, e := w.Prepare()
	if e != nil {
		return e
	}
	defer lock.Release()
	if interrupt.Interrupted() {
		return InterruptedError()
	}
	p := &pipeline{d: d, w: w, terminal: terminal, steps: steps, interrupt: interrupt}
	start := time.Now()
	p.log = openEventLog(w, start)
	p.log.write(event{Event: eventRunStarted, Time: FormatTime(start)})
	p.terminal.started(d.RootName, w.Display(w.Root), FormatTime(start))
	final := p.execute()
	if final == nil && p.log.failed {
		final = p.logError()
	}
	code := 0
	if final != nil {
		code = final.Code
	}
	end := time.Now()
	total := end.Sub(start).Milliseconds()
	p.log.write(event{Event: eventRunFinished, Time: FormatTime(end), ExitCode: intPointer(code), DurationMilliseconds: int64Pointer(total)})
	p.log.close()
	p.terminal.finished(FormatTime(end), total)
	if final == nil && p.log.failed {
		final = p.logError()
	}
	return final
}

func (p *pipeline) logError() *Error {
	d := p.w.Display(p.w.LogsDir())
	return &Error{Code: CodeLogWriteFailed, Err: errors.New(MessageLogWriteFailed), Detail: DetailOSError(d, errors.New(reasonEventLogWrite)), Hint: HintsFor(CodeLogWriteFailed, HintKeyPath, d)}
}

func (p *pipeline) execute() *Error {
	if p.interrupt.Interrupted() {
		return InterruptedError()
	}
	if e := Verify(p.d, p.terminal); e != nil {
		return e
	}
	if p.interrupt.Interrupted() {
		return InterruptedError()
	}
	if p.d.Limit > 0 {
		if size := DirSize(p.w.Root); size > p.d.Limit {
			return LimitError(size, p.d.Limit, p.d.RootName)
		}
	}
	if p.interrupt.Interrupted() {
		return InterruptedError()
	}
	var failure *Error
	var previous *previousReference
	all := append(append([]*Step{}, p.d.Prerun...), p.steps...)
	for _, s := range all {
		if failure != nil {
			p.log.write(event{Event: stateCanceled, Step: s.Name, Time: FormatTime(time.Now())})
			continue
		}
		result := p.executeStep(s, previous)
		p.report(s, result)
		skip := s.OnError == onErrorSkip && result.state == stateFailed
		if (result.state == stateFailed || result.state == stateCanceled) && !skip {
			failure = result.err
		}
		previous = &previousReference{name: s.Name, isPrerun: s.IsPrerun, dir: result.workDir}
	}
	if p.interrupt.Interrupted() {
		return InterruptedError()
	}
	return failure
}

func (p *pipeline) report(s *Step, result stepResult) {
	p.terminal.stateLine(s.Name, result.state, result.durationMilliseconds)
	if result.exited && result.exitCode != 0 {
		if content, err := os.ReadFile(filepath.Join(result.workDir, StderrFileName)); err == nil {
			p.terminal.processStderr(content)
		}
	}
	event := event{Event: result.state, Step: s.Name, Time: FormatTime(time.Now()), DurationMilliseconds: int64Pointer(result.durationMilliseconds)}
	if !s.IsPrerun {
		event.Footprint = result.footprint
	}
	if result.exited {
		event.ExitCode = intPointer(result.exitCode)
	}
	p.log.write(event)
}

func configDisplay(s *Step) string { return s.file.source.display }

func (p *pipeline) executeStep(s *Step, previous *previousReference) stepResult {
	t0 := time.Now()
	result := p.executeSteps(s, previous)
	result.durationMilliseconds = time.Since(t0).Milliseconds()
	if result.state == "" {
		result.state = stateFailed
	}
	if result.err != nil && result.err.Code == CodeInterrupted {
		result.state = stateCanceled
	}
	if result.workDir == "" {
		if s.IsPrerun {
			result.workDir = p.w.PrerunDir(s.Name)
		} else if result.footprint != "" {
			result.workDir = p.w.FootprintDir(result.footprint)
		}
	}
	return result
}

func (p *pipeline) executeSteps(s *Step, previous *previousReference) stepResult {
	var result stepResult
	fail := func(e *Error) stepResult {
		result.err = e
		result.state = stateFailed
		return result
	}
	w, rootDir := p.w, p.d.RootDir
	if p.interrupt.Interrupted() {
		return fail(InterruptedError())
	}
	references := usedOutputs(s)
	if s.Subcommand != "" {
		references = nil
		if previous != nil {
			references = []string{channelStdout, channelStderr, channelCode}
		}
	}
	if len(references) > 0 && previous.dir == "" {
		return fail(previousNotFound(previous.name, previous, s.Name))
	}
	for _, k := range references {
		f := previous.file(k)
		if _, err := os.Stat(f); err != nil {
			d := w.Display(f)
			if os.IsNotExist(err) {
				return fail(previousNotFound(d, previous, s.Name))
			}
			return fail(previousReadFailed(d, err))
		}
	}
	_, empty, err := matchPatterns(rootDir, s, s.Sources)
	if err != nil {
		return fail(p.sourcesReadError(err))
	}
	if len(empty) > 0 {
		detail := DetailStepNoMatch(s.Name, empty[0])
		if s.IsPrerun {
			detail = DetailPrerunNoMatch(s.Name, empty[0])
		}
		return fail(&Error{Code: CodeSourcesNotFound, Err: errors.New(MessageSourcesNotFound), Detail: detail, Hint: HintsFor(CodeSourcesNotFound, hintKeyPattern, empty[0], hintKeyFile, configDisplay(s))})
	}
	var resolved, subcommand *program
	var e *Error
	if s.Subcommand != "" {
		subcommand, e = resolveSubcommand(s.Subcommand)
	} else {
		resolved, e = resolveProgram(w, s)
	}
	if e != nil {
		return fail(e)
	}
	env := mergedEnv(s)
	if !s.IsPrerun {
		result.footprint = StepFootprint(rootDir, s)
		result.workDir = w.FootprintDir(result.footprint)
	} else {
		result.workDir = w.PrerunDir(s.Name)
	}
	if p.interrupt.Interrupted() {
		return fail(InterruptedError())
	}
	if !s.IsPrerun && !s.Overwrite {
		skip, ee := w.isSkippable(result.workDir)
		if ee != nil {
			return fail(ee)
		}
		if skip {
			result.state = stateSkipped
			return result
		}
	}
	stdoutFile, stderrFile, ee := p.createOutputFiles(result.workDir)
	if ee != nil {
		return fail(ee)
	}
	if p.interrupt.Interrupted() {
		stdoutFile.Close()
		stderrFile.Close()
		return fail(InterruptedError())
	}
	if ee := p.writeVersionFile(result.workDir); ee != nil {
		stdoutFile.Close()
		stderrFile.Close()
		return fail(ee)
	}
	var args []string
	if subcommand != nil {
		if ee := p.writeStepFile(result.workDir, s); ee != nil {
			stdoutFile.Close()
			stderrFile.Close()
			return fail(ee)
		}
		resolved, args = subcommandArgs(subcommand, result.workDir, previous)
	} else {
		args = append(append([]string{}, s.Run[1:]...), replaceArgs(s.Args, previous)...)
	}
	sets := [][2]string{{envStepName, s.Name}, {envStepRoot, rootDir}}
	for _, event := range s.Env {
		sets = append(sets, [2]string{event.Name, env[event.Name]})
	}
	sink := func(f *os.File) func([]byte) error {
		return func(b []byte) error {
			if _, err := f.Write(b); err != nil {
				return &ReadError{Path: f.Name(), Err: err}
			}
			return nil
		}
	}
	event := event{Event: stateRunning, Step: s.Name, Time: FormatTime(time.Now())}
	if !s.IsPrerun {
		event.Footprint = result.footprint
	}
	p.log.write(event)
	result.started = true
	process, pathError := runProcess(w, processInput{
		program:    resolved,
		args:       args,
		dir:        s.Dir,
		configFile: configDisplay(s),
		env:        buildEnv(os.Environ(), sets),
		stdout:     sink(stdoutFile),
		stderr:     sink(stderrFile),
	}, p.interrupt)
	stdoutCloseError, stderrCloseError := stdoutFile.Close(), stderrFile.Close()
	if pathError != nil {
		return fail(pathError)
	}
	if process.sinkError == nil && stdoutCloseError != nil {
		process.sinkError = &ReadError{Path: stdoutFile.Name(), Err: stdoutCloseError}
	}
	if process.sinkError == nil && stderrCloseError != nil {
		process.sinkError = &ReadError{Path: stderrFile.Name(), Err: stderrCloseError}
	}
	if process.canceled {
		return fail(InterruptedError())
	}
	if process.sinkError != nil {
		var readError *ReadError
		path, cause := "", process.sinkError
		if errors.As(process.sinkError, &readError) {
			path, cause = readError.Path, readError.Err
		}
		d := w.Display(path)
		return fail(&Error{Code: CodeCaptureFileWriteFailed, Err: errors.New(MessageCaptureFileWriteFailed), Detail: DetailOSError(d, cause), Hint: HintsFor(CodeCaptureFileWriteFailed, HintKeyPath, d)})
	}
	result.exited = true
	result.exitCode = process.exitCode
	if process.exitCode == 0 && process.outputOpen {
		return fail(&Error{Code: CodeOutputNotClosed, Err: errors.New(MessageOutputNotClosed), Detail: s.Name, Hint: HintsFor(CodeOutputNotClosed, hintKeyName, s.Name)})
	}
	if ee := p.writeCodeFile(result.workDir, process.exitCode); ee != nil {
		return fail(ee)
	}
	if process.exitCode != 0 {
		if s.IsPrerun {
			return fail(&Error{Code: CodePrerunFailed, Err: errors.New(MessagePrerunFailed)})
		}
		return fail(&Error{Code: CodeStepFailed, Err: errors.New(MessageStepFailed)})
	}
	result.state = stateSucceeded
	return result
}

func (p *pipeline) sourcesReadError(err error) *Error {
	var readError *ReadError
	errors.As(err, &readError)
	d := p.w.Display(readError.Path)
	return &Error{Code: CodeSourcesReadFailed, Err: errors.New(MessageSourcesReadFailed), Detail: DetailOSError(d, readError.Err), Hint: HintsFor(CodeSourcesReadFailed, HintKeyPath, d)}
}

func (p *pipeline) createOutputFiles(dir string) (*os.File, *os.File, *Error) {
	failed := func(path string, err error) *Error {
		d := p.w.Display(path)
		return &Error{Code: CodeCaptureFileCreateFailed, Err: errors.New(MessageCaptureFileCreateFailed), Detail: DetailOSError(d, err), Hint: HintsFor(CodeCaptureFileCreateFailed, HintKeyPath, d)}
	}
	if err := os.RemoveAll(dir); err != nil {
		return nil, nil, failed(dir, err)
	}
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return nil, nil, failed(dir, err)
	}
	stdoutPath, stderrPath := filepath.Join(dir, StdoutFileName), filepath.Join(dir, StderrFileName)
	stdoutFile, err := os.OpenFile(stdoutPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return nil, nil, failed(stdoutPath, err)
	}
	stderrFile, err := os.OpenFile(stderrPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		stdoutFile.Close()
		return nil, nil, failed(stderrPath, err)
	}
	return stdoutFile, stderrFile, nil
}

func (p *pipeline) writeCodeFile(dir string, exitCode int) *Error {
	path := filepath.Join(dir, CodeFileName)
	if err := os.WriteFile(path, []byte(strconv.Itoa(exitCode)), 0o666); err != nil {
		d := p.w.Display(path)
		return &Error{Code: CodeCaptureFileWriteFailed, Err: errors.New(MessageCaptureFileWriteFailed), Detail: DetailOSError(d, err), Hint: HintsFor(CodeCaptureFileWriteFailed, HintKeyPath, d)}
	}
	return nil
}

func (p *pipeline) writeVersionFile(dir string) *Error {
	path := filepath.Join(dir, versionFileName)
	if err := os.WriteFile(path, []byte(Version), 0o666); err != nil {
		d := p.w.Display(path)
		return &Error{Code: CodeCaptureFileWriteFailed, Err: errors.New(MessageCaptureFileWriteFailed), Detail: DetailOSError(d, err), Hint: HintsFor(CodeCaptureFileWriteFailed, HintKeyPath, d)}
	}
	return nil
}

func (p *pipeline) writeStepFile(dir string, s *Step) *Error {
	path := filepath.Join(dir, StepFileName)
	content, err := yaml.Marshal(s.node)
	if err == nil {
		err = os.WriteFile(path, content, 0o666)
	}
	if err != nil {
		d := p.w.Display(path)
		return &Error{Code: CodeCaptureFileWriteFailed, Err: errors.New(MessageCaptureFileWriteFailed), Detail: DetailOSError(d, err), Hint: HintsFor(CodeCaptureFileWriteFailed, HintKeyPath, d)}
	}
	return nil
}

func replaceArgs(args []string, previous *previousReference) []string {
	out := make([]string, len(args))
	for i, a := range args {
		switch {
		case a == referenceStdout:
			out[i] = previous.file(channelStdout)
		case a == referenceStderr:
			out[i] = previous.file(channelStderr)
		case a == referenceCode:
			out[i] = previous.file(channelCode)
		case strings.HasPrefix(a, escapePrefix):
			out[i] = a[1:]
		default:
			out[i] = a
		}
	}
	return out
}

func previousNotFound(display string, reference *previousReference, step string) *Error {
	hints := Hints([]string{HintPreviousStep}, hintKeyPreviousStep, reference.name, hintKeyStep, step)
	if reference.isPrerun {
		hints = Hints([]string{HintPreviousPrerun}, hintKeyName, reference.name)
	}
	return &Error{Code: CodePreviousOutputNotFound, Err: errors.New(MessagePreviousOutputNotFound), Detail: display, Hint: hints}
}

func previousReadFailed(display string, err error) *Error {
	return &Error{Code: CodePreviousOutputReadFailed, Err: errors.New(MessagePreviousOutputReadFailed), Detail: DetailOSError(display, err), Hint: HintsFor(CodePreviousOutputReadFailed, HintKeyPath, display)}
}

func buildEnv(base []string, sets [][2]string) []string {
	out := append([]string{}, base...)
	for _, keyValues := range sets {
		replaced := false
		for i, e := range out {
			k, _, _ := strings.Cut(e, envSeparator)
			if sameVariableName(k, keyValues[0]) {
				if !replaced {
					out[i] = keyValues[0] + envSeparator + keyValues[1]
					replaced = true
				} else {
					out[i] = ""
				}
			}
		}
		if !replaced {
			out = append(out, keyValues[0]+envSeparator+keyValues[1])
		}
	}
	var clean []string
	for _, e := range out {
		if e != "" {
			clean = append(clean, e)
		}
	}
	return clean
}
