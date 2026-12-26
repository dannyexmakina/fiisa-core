package fiisa

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

const pipelineYAML = `version: 1
requirement:
  tools: [sh]
prerun:
  - name: pre
    run: [sh, -c, "echo pre-out"]
steps:
  - name: a
    sources: [in.txt]
    output: out/a.txt
    run: [sh, -c, "cat in.txt; echo a-out"]
  - name: b
    run: [sh, -c, "cat \"$0\"; printf partial"]
    args: [$stdout]
`

type runFixture struct {
	dir    string
	stdout bytes.Buffer
	stderr bytes.Buffer
}

func TestReplaceArgs(t *testing.T) {
	previous := &previousReference{name: "a", dir: filepath.Join("w", "a")}
	tests := []struct {
		name   string
		inputs []string
		want   []string
	}{
		{"空", []string{}, []string{}},
		{"stdout", []string{"$stdout"}, []string{filepath.Join("w", "a", "stdout")}},
		{"stderr", []string{"--in", "$stderr"}, []string{"--in", filepath.Join("w", "a", "stderr")}},
		{"exit", []string{"$code"}, []string{filepath.Join("w", "a", "code")}},
		{"ステップ名の参照は置換しない", []string{"$x-y.stdout"}, []string{"$x-y.stdout"}},
		{"$$", []string{"$$HOME", "$$", "$$code"}, []string{"$HOME", "$", "$code"}},
		{"部分一致は置換しない", []string{"x$stdout", "$stdoutx"}, []string{"x$stdout", "$stdoutx"}},
		{"そのまま", []string{"a b", "", "./p"}, []string{"a b", "", "./p"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := replaceArgs(testCase.inputs, previous); !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("got %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestBuildEnv(t *testing.T) {
	tests := []struct {
		name string
		base []string
		sets [][2]string
		want []string
	}{
		{"追加", []string{"A=1"}, [][2]string{{"B", "2"}}, []string{"A=1", "B=2"}},
		{"上書き", []string{"A=1", "B=2"}, [][2]string{{"A", "x"}}, []string{"A=x", "B=2"}},
		{"後のものが優先", []string{}, [][2]string{{"A", "1"}, {"A", "2"}}, []string{"A=2"}},
		{"重複の除去", []string{"A=1", "B=2", "A=3"}, [][2]string{{"A", "x"}}, []string{"A=x", "B=2"}},
		{"空の値", []string{"A=1"}, [][2]string{{"A", ""}}, []string{"A="}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := buildEnv(testCase.base, testCase.sets); !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("got %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestBuildEnvCaseInsensitiveOnWindows(t *testing.T) {
	got := buildEnv([]string{"Path=a"}, [][2]string{{"PATH", "b"}})
	want := []string{"Path=a", "PATH=b"}
	if runtime.GOOS == "windows" {
		want = []string{"PATH=b"}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBuildEnvDoesNotModifyBase(t *testing.T) {
	base := []string{"A=1"}
	buildEnv(base, [][2]string{{"A", "2"}})
	if base[0] != "A=1" {
		t.Errorf("base = %q", base)
	}
}

func TestInterruptState(t *testing.T) {
	s := NewInterrupt()
	if s.Interrupted() {
		t.Fatal("初期状態で interrupted")
	}
	closed := func(c <-chan struct{}) bool {
		select {
		case <-c:
			return true
		default:
			return false
		}
	}
	s.signal()
	if !s.Interrupted() || !closed(s.first()) || closed(s.second()) {
		t.Fatal("1 回目の受信の状態が不正")
	}
	s.signal()
	if !closed(s.second()) {
		t.Fatal("2 回目の受信の状態が不正")
	}
	s.signal()
}

func TestPreviousReferenceFile(t *testing.T) {
	p := &previousReference{dir: "d"}
	if p.file("stdout") != filepath.Join("d", "stdout") {
		t.Errorf("file = %q", p.file("stdout"))
	}
}

func TestRunPipelineEndToEnd(t *testing.T) {
	f := newRunFixture(t, pipelineYAML)
	if err := os.WriteFile(filepath.Join(f.dir, "in.txt"), []byte("hello"), 0o666); err != nil {
		t.Fatal(err)
	}
	if e := f.run(t, nil); e != nil {
		t.Fatalf("1 回目: %v\n%s", e, f.stderr.String())
	}
	if f.stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", f.stdout.String())
	}
	for name, want := range map[string]string{"pre": "pre-out\n", "a": "helloa-out\n", "b": "helloa-out\npartial"} {
		if got := f.workStdout(t, name); got != want {
			t.Errorf("%s の stdout ファイル = %q, want %q", name, got, want)
		}
	}
	for _, s := range []string{"config: ", "dir: ", "started: ", "- pre: succeeded ", "- a: succeeded ", "- b: succeeded ", "finished: ", "total: "} {
		if !strings.Contains(f.stderr.String(), s) {
			t.Errorf("stderr に %q がない: %q", s, f.stderr.String())
		}
	}
	if _, err := os.Stat(filepath.Join(f.dir, "out", "a.txt")); !os.IsNotExist(err) {
		t.Errorf("output: err = %v", err)
	}

	if e := f.run(t, nil); e != nil {
		t.Fatalf("2 回目: %v", e)
	}
	if !strings.Contains(f.stderr.String(), "- a: skipped ") {
		t.Errorf("a が skipped でない: %q", f.stderr.String())
	}

	if err := os.Remove(filepath.Join(f.stepDir(t, "a"), StdoutFileName)); err != nil {
		t.Fatal(err)
	}
	if e := f.run(t, nil); e != nil {
		t.Fatalf("3 回目: %v", e)
	}
	if !strings.Contains(f.stderr.String(), "- a: succeeded ") {
		t.Errorf("a が succeeded でない: %q", f.stderr.String())
	}
	if got := f.workStdout(t, "a"); got != "helloa-out\n" {
		t.Errorf("a の stdout ファイル = %q", got)
	}

	event := f.events(t)
	for _, s := range []string{`"event":"run_started"`, `"event":"running"`, `"event":"skipped"`, `"event":"run_finished","exit_code":0`} {
		if !strings.Contains(event, s) {
			t.Errorf("ログに %s がない", s)
		}
	}
}

func TestRunPipelineFailure(t *testing.T) {
	tests := []struct {
		name     string
		yamlText string
		code     int
		stderrs  []string
	}{
		{"ステップの失敗と後続の canceled", `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    run: [sh, -c, "exit 3"]
  - name: b
    run: [sh, -c, "exit 0"]
`, CodeStepFailed, []string{"- a: failed "}},
		{"出力の未終了と後続の canceled", `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    run: [sh, -c, "set -m; sleep 3 & echo x"]
  - name: b
    run: [sh, -c, "exit 0"]
`, CodeOutputNotClosed, []string{"- a: failed "}},
		{"prerun の失敗", `version: 1
requirement:
  tools: [sh]
prerun:
  - name: p
    run: [sh, -c, "exit 2"]
steps:
  - name: a
    run: [sh, -c, "exit 0"]
`, CodePrerunFailed, []string{"- p: failed "}},
		{"sources の一致 0 件", `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    sources: [missing.txt]
    run: [sh, -c, "exit 0"]
`, CodeSourcesNotFound, []string{"- a: failed "}},
		{"run の先頭要素が存在しない", `version: 1
steps:
  - name: a
    run: [./missing.sh]
`, CodeProgramNotFound, []string{"- a: failed "}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			f := newRunFixture(t, testCase.yamlText)
			e := f.run(t, nil)
			if e == nil || e.Code != testCase.code {
				t.Fatalf("e = %v, want code %d\n%s", e, testCase.code, f.stderr.String())
			}
			for _, s := range testCase.stderrs {
				if !strings.Contains(f.stderr.String(), s) {
					t.Errorf("stderr に %q がない: %q", s, f.stderr.String())
				}
			}
			if strings.Contains(f.stderr.String(), "canceled") {
				t.Errorf("実行しないステップを表示した: %q", f.stderr.String())
			}
			if !strings.Contains(f.events(t), `"event":"run_finished","exit_code":`) {
				t.Errorf("run_finished がない")
			}
		})
	}
}

func TestRunPipelineTerminalOutput(t *testing.T) {
	f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    run: [sh, -c, "echo a-out; echo a-err >&2"]
  - name: b
    run: [sh, -c, "echo b-out; echo b-err >&2; printf b-last >&2; exit 3"]
  - name: c
    run: [sh, -c, "exit 0"]
`)
	if e := f.run(t, nil); e == nil || e.Code != CodeStepFailed {
		t.Fatalf("e = %v", e)
	}
	want := regexp.MustCompile(`^config: \S+\ndir: \S+\nstarted: \S+Z\n- a: succeeded \d+\.\d{3}s\n- b: failed \d+\.\d{3}s\nb-err\nb-last\nfinished: \S+Z\ntotal: \d+\.\d{3}s\n$`)
	if !want.MatchString(f.stderr.String()) {
		t.Errorf("stderr = %q", f.stderr.String())
	}
	if f.stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", f.stdout.String())
	}
}

func TestRunPipelineVersionFile(t *testing.T) {
	f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
prerun:
  - name: p
    run: [sh, -c, "exit 0"]
steps:
  - name: a
    run: [sh, -c, "exit 0"]
`)
	if e := f.run(t, nil); e != nil {
		t.Fatalf("%v\n%s", e, f.stderr.String())
	}
	for _, name := range []string{"p", "a"} {
		if b, err := os.ReadFile(filepath.Join(f.stepDir(t, name), versionFileName)); err != nil || string(b) != Version {
			t.Errorf("%s の version = %q, %v", name, b, err)
		}
	}
}

func TestRunPipelineInterruptedBeforeStart(t *testing.T) {
	f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    run: [sh, -c, "exit 0"]
`)
	interrupt := NewInterrupt()
	interrupt.signal()
	e := f.runWith(t, nil, interrupt)
	if e == nil || e.Code != CodeInterrupted {
		t.Fatalf("e = %v, want code %d", e, CodeInterrupted)
	}
	if f.stderr.Len() != 0 {
		t.Errorf("stderr = %q", f.stderr.String())
	}
}

func TestLogErrorCode(t *testing.T) {
	w, _ := testWorkDir(t)
	p := &pipeline{w: w}
	e := p.logError()
	if e.Code != CodeLogWriteFailed || e.Err.Error() != MessageLogWriteFailed {
		t.Errorf("e = %+v", e)
	}
}

func TestInterruptedError(t *testing.T) {
	e := InterruptedError()
	if e.Code != CodeInterrupted || e.Err.Error() != MessageInterrupted {
		t.Errorf("e = %+v", e)
	}
}

func TestRunPipelineNonZeroExitWritesCode(t *testing.T) {
	f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    run: [sh, -c, "echo x; exit 3"]
`)
	for i := 0; i < 2; i++ {
		e := f.run(t, nil)
		if e == nil || e.Code != CodeStepFailed {
			t.Fatalf("%d 回目: e = %v", i+1, e)
		}
		if !strings.Contains(f.stderr.String(), "- a: failed ") {
			t.Errorf("%d 回目: stderr = %q", i+1, f.stderr.String())
		}
	}
	b, err := os.ReadFile(filepath.Join(f.stepDir(t, "a"), CodeFileName))
	if err != nil || string(b) != "3" {
		t.Errorf("code = %q, %v", b, err)
	}
}
func TestRunPipelineOnError(t *testing.T) {
	tests := []struct {
		name    string
		onerror string
		code    int
		b       bool
	}{
		{"skip", "\n    onerror: skip", 0, true},
		{"stop", "\n    onerror: stop", CodeStepFailed, false},
		{"default", "", CodeStepFailed, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    run: [sh, -c, "exit 3"]`+tt.onerror+`
  - name: b
    run: [sh, -c, "cat \"$0\""]
    args: [$code]
`)
			e := f.run(t, nil)
			if tt.code == 0 && e != nil || tt.code != 0 && (e == nil || e.Code != tt.code) {
				t.Fatalf("e = %v, want code %d", e, tt.code)
			}
			if !strings.Contains(f.stderr.String(), "- a: failed ") {
				t.Errorf("stderr = %q", f.stderr.String())
			}
			if got := strings.Contains(f.stderr.String(), "- b: succeeded "); got != tt.b {
				t.Errorf("b の実行 = %v, want %v: stderr = %q", got, tt.b, f.stderr.String())
			}
			if tt.b {
				if got := f.workStdout(t, "b"); got != "3" {
					t.Errorf("b の stdout ファイル = %q, want %q", got, "3")
				}
			}
		})
	}
}

func TestRunPipelineOnErrorSkipBeforeProcess(t *testing.T) {
	f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    run: [sh, -c, "exit 0"]
    sources: [missing.txt]
    onerror: skip
  - name: b
    run: [sh, -c, "echo b"]
`)
	if e := f.run(t, nil); e != nil {
		t.Fatalf("%v\n%s", e, f.stderr.String())
	}
	if !strings.Contains(f.stderr.String(), "- a: failed ") || !strings.Contains(f.stderr.String(), "- b: succeeded ") {
		t.Errorf("stderr = %q", f.stderr.String())
	}
}

func TestRunPipelineOnErrorSkipPreviousWithoutDirectory(t *testing.T) {
	f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    run: [sh, -c, "exit 0"]
    sources: [missing.txt]
    onerror: skip
  - name: b
    run: [sh, -c, "cat \"$0\""]
    args: [$stdout]
`)
	if err := os.WriteFile(filepath.Join(f.dir, "stdout"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(f.dir)
	e := f.run(t, nil)
	if e == nil || e.Code != CodePreviousOutputNotFound || e.Detail != "a" {
		t.Fatalf("e = %v", e)
	}
	if !strings.Contains(f.stderr.String(), "- b: failed ") {
		t.Errorf("stderr = %q", f.stderr.String())
	}
}

func TestRunPipelineOverwrite(t *testing.T) {
	f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    overwrite: true
    run: [sh, -c, "echo x"]
`)
	for i := 0; i < 2; i++ {
		if e := f.run(t, nil); e != nil {
			t.Fatalf("%d 回目: %v", i+1, e)
		}
		if !strings.Contains(f.stderr.String(), "- a: succeeded ") {
			t.Errorf("%d 回目: stderr = %q", i+1, f.stderr.String())
		}
	}
}

func TestRunPipelineOverwriteRecreatesFolder(t *testing.T) {
	f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    overwrite: true
    run: [sh, -c, "echo x"]
  - name: b
    run: [sh, -c, "echo b"]
`)
	if e := f.run(t, nil); e != nil {
		t.Fatal(e)
	}
	extra := filepath.Join(f.stepDir(t, "a"), "extra")
	if err := os.WriteFile(extra, []byte("x"), 0o666); err != nil {
		t.Fatal(err)
	}
	if e := f.run(t, nil); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(f.stderr.String(), "- a: succeeded ") || !strings.Contains(f.stderr.String(), "- b: skipped ") {
		t.Fatalf("stderr = %q", f.stderr.String())
	}
	if _, err := os.Stat(extra); !os.IsNotExist(err) {
		t.Errorf("folder of a was not recreated: err = %v", err)
	}
}
func TestRunPipelineCacheErrors(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root は権限を無視する")
	}
	tests := []struct {
		name      string
		overwrite string
		target    string
		mode      os.FileMode
		code      int
	}{
		{"code read failed", "false", CodeFileName, 0o000, CodeCacheReadFailed},
		{"folder remove failed", "true", "", 0o555, CodeCaptureFileCreateFailed},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    overwrite: `+testCase.overwrite+`
    run: [sh, -c, "echo x"]
`)
			if e := f.run(t, nil); e != nil {
				t.Fatal(e)
			}
			p := filepath.Join(f.stepDir(t, "a"), testCase.target)
			os.Chmod(p, testCase.mode)
			t.Cleanup(func() { os.Chmod(p, 0o777) })
			e := f.run(t, nil)
			if e == nil || e.Code != testCase.code || !strings.Contains(f.stderr.String(), "- a: failed ") {
				t.Fatalf("got %v, stderr = %q", e, f.stderr.String())
			}
		})
	}
}
func TestRunPipelineExitReference(t *testing.T) {
	f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    run: [sh, -c, "echo a-out"]
  - name: b
    overwrite: true
    run: [sh, -c, "cat \"$0\"; echo; cat \"$1\"; cat \"$2\"; echo"]
    args: [$code, $stdout, $code]
`)
	for i := 0; i < 2; i++ {
		if e := f.run(t, nil); e != nil {
			t.Fatalf("%d 回目: %v\n%s", i+1, e, f.stderr.String())
		}
		if got, want := f.workStdout(t, "b"), "0\na-out\n0\n"; got != want {
			t.Errorf("%d 回目: b の stdout ファイル = %q, want %q", i+1, got, want)
		}
	}
}

func TestRunPipelineSubcommand(t *testing.T) {
	f := newRunFixture(t, `version: 1
requirement:
  tools: [sh]
prerun:
  - name: p
    run: [sh, -c, "echo p-out"]
steps:
  - name: a
    subcommand: x
    model: m
`)
	binaryDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binaryDir, "fiisa-x"), []byte("#!/bin/sh\necho \"$1 $3 $5 $4\"\ncat \"$6/$4/stdout\" \"$6/$4/code\"\necho\ncat \"$6/$2/version\"\necho\ncat \"$6/$2/step\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh が見つからない")
	}
	t.Setenv("PATH", binaryDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if e := f.run(t, nil); e != nil {
		t.Fatalf("%v\n%s", e, f.stderr.String())
	}
	want := "--current --prev --cachedir " + hashBytes([]byte("p")) + "\np-out\n0\n" + Version + "\nname: a\nsubcommand: x\nmodel: m\n"
	if got := f.workStdout(t, "a"); got != want {
		t.Errorf("a の stdout ファイル = %q, want %q", got, want)
	}

	t.Setenv("PATH", filepath.Dir(sh))
	e := f.run(t, nil)
	if e == nil || e.Code != CodeSubcommandNotFound {
		t.Fatalf("e = %v", e)
	}
}

func TestCheckRun(t *testing.T) {
	a := &Step{Name: "a", Env: []envVariable{{Name: "X", Value: "1"}}}
	b := &Step{Name: "b", Args: []string{"$stdout"}}
	d := &Config{Steps: []*Step{a, b}, byName: map[string]*Step{"a": a, "b": b}}
	tests := []struct {
		name string
		args []string
		code int
	}{
		{"成功", []string{"a"}, 0},
		{"存在しないステップ", []string{"x"}, CodeStepNotFound},
		{"重複したステップ", []string{"a", "a"}, CodeDuplicateStepArgument},
		{"前段なしの参照", []string{"b"}, CodePreviousStepNotSpecified},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, e := checkRun(d, testCase.args)
			if testCase.code == 0 {
				if e != nil {
					t.Fatalf("e = %v", e)
				}
				return
			}
			if e == nil || e.Code != testCase.code {
				t.Fatalf("e = %v, want code %d", e, testCase.code)
			}
		})
	}
}

func newRunFixture(t *testing.T, yamlText string) *runFixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh を前提とする")
	}
	f := &runFixture{dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(f.dir, "fiisa.yml"), []byte(yamlText), 0o666); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *runFixture) run(t *testing.T, steps []*Step) *Error {
	t.Helper()
	return f.runWith(t, steps, NewInterrupt())
}

func (f *runFixture) runWith(t *testing.T, steps []*Step, interrupt *Interrupt) *Error {
	t.Helper()
	d, e := LoadConfig(filepath.Join(f.dir, "fiisa.yml"))
	if e != nil {
		t.Fatalf("LoadConfig: %v", e)
	}
	if steps == nil {
		steps = d.Steps
	}
	f.stdout.Reset()
	f.stderr.Reset()
	return runPipeline(d, "", steps, NewTerminal(&f.stdout, &f.stderr), interrupt)
}

func (f *runFixture) events(t *testing.T) string {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(f.dir, ".fiisa", "*", "logs", "*", "events.jsonl"))
	var all []string
	for _, p := range m {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, string(b))
	}
	return strings.Join(all, "")
}

func (f *runFixture) stepDir(t *testing.T, name string) string {
	t.Helper()
	roots, _ := filepath.Glob(filepath.Join(f.dir, ".fiisa", "*"))
	if len(roots) != 1 {
		t.Fatalf(".fiisa の配下 = %q", roots)
	}
	d, e := LoadConfig(filepath.Join(f.dir, "fiisa.yml"))
	if e != nil {
		t.Fatalf("LoadConfig: %v", e)
	}
	if s, ok := d.StepByName(name); ok {
		return filepath.Join(roots[0], StepFootprint(d.RootDir, s))
	}
	return filepath.Join(roots[0], PrerunID(name))
}

func (f *runFixture) workStdout(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.stepDir(t, name), StdoutFileName))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func TestSelectSteps(t *testing.T) {
	a, b := &Step{Name: "a"}, &Step{Name: "b"}
	d := &Config{Steps: []*Step{a, b}, byName: map[string]*Step{"a": a, "b": b}}
	tests := []struct {
		name  string
		args  []string
		code  int
		count int
		first string
	}{
		{name: "省略はルートの steps", args: nil, count: 2},
		{name: "指定", args: []string{"b"}, count: 1},
		{name: "定義ファイルの記述順", args: []string{"b", "a"}, count: 2, first: "a"},
		{name: "存在しない", args: []string{"x"}, code: CodeStepNotFound},
		{name: "重複", args: []string{"a", "a"}, code: CodeDuplicateStepArgument},
		{name: "存在しないものを重複より先に検査", args: []string{"a", "a", "x"}, code: CodeStepNotFound},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, e := SelectSteps(d, testCase.args)
			if testCase.code != 0 {
				if e == nil || e.Code != testCase.code {
					t.Fatalf("error = %v, want code %d", e, testCase.code)
				}
				return
			}
			if e != nil || len(got) != testCase.count {
				t.Fatalf("got %d steps, %v; want %d", len(got), e, testCase.count)
			}
			if testCase.first != "" && got[0].Name != testCase.first {
				t.Errorf("first = %q, want %q", got[0].Name, testCase.first)
			}
		})
	}
}

func TestRunPipelineSubcommandWithoutRun(t *testing.T) {
	f := newRunFixture(t, `version: 1
steps:
  - name: a
    subcommand: x
`)
	binaryDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binaryDir, "fiisa-x"), []byte("#!/bin/sh\necho \"$# $1 $3\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh が見つからない")
	}
	t.Setenv("PATH", binaryDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if e := f.run(t, nil); e != nil {
		t.Fatalf("%v\n%s", e, f.stderr.String())
	}
	want := "4 --current --cachedir\n"
	if got := f.workStdout(t, "a"); got != want {
		t.Errorf("a の stdout ファイル = %q, want %q", got, want)
	}
}

func TestRunPipelineSubcommandSkipped(t *testing.T) {
	f := newRunFixture(t, `version: 1
steps:
  - name: a
    subcommand: x
`)
	binaryDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binaryDir, "fiisa-x"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binaryDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if e := f.run(t, nil); e != nil {
		t.Fatalf("%v\n%s", e, f.stderr.String())
	}
	dir := f.stepDir(t, "a")
	content, err := os.ReadFile(filepath.Join(dir, StepFileName))
	if err != nil || string(content) != "name: a\nsubcommand: x\n" {
		t.Errorf("step = %q, %v", content, err)
	}
	if err := os.Remove(filepath.Join(dir, StepFileName)); err != nil {
		t.Fatal(err)
	}
	if e := f.run(t, nil); e != nil {
		t.Fatalf("%v\n%s", e, f.stderr.String())
	}
	if !strings.Contains(f.stderr.String(), "- a: skipped ") {
		t.Errorf("stderr = %q", f.stderr.String())
	}
}
func TestWriteVersionFile(t *testing.T) {
	root := t.TempDir()
	p := &pipeline{w: NewWorkDir(&Config{RootDir: root, RootName: "fiisa.yml"}, filepath.Join(root, ".fiisa"))}
	if e := p.writeVersionFile(root); e != nil {
		t.Fatalf("e = %v", e)
	}
	if b, err := os.ReadFile(filepath.Join(root, "version")); err != nil || string(b) != Version {
		t.Errorf("version = %q, %v", b, err)
	}
	e := p.writeVersionFile(filepath.Join(root, "missing"))
	if e == nil || e.Code != CodeCaptureFileWriteFailed || !HasMessage(e, MessageCaptureFileWriteFailed) {
		t.Errorf("e = %v, want exit code %d", e, CodeCaptureFileWriteFailed)
	}
}
