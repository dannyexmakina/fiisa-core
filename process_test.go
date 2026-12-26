package fiisa

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

type collector struct {
	mutex  sync.Mutex
	buffer []byte
}

func (c *collector) String() string {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return string(c.buffer)
}

func TestRunProcessExitCode(t *testing.T) {
	program := shProgram(t)
	w, dir := testWorkDir(t)
	tests := []struct {
		name   string
		script string
		code   int
		stdout string
		stderr string
	}{
		{"成功", "echo out; echo err >&2", 0, "out\n", "err\n"},
		{"終了コード 3", "exit 3", 3, "", ""},
		{"出力と失敗", "printf abc; exit 1", 1, "abc", ""},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var out, errorBuffer collector
			result, e := runProcess(w, processInput{program: program, args: []string{"-c", testCase.script}, dir: dir, env: os.Environ(), stdout: out.sink, stderr: errorBuffer.sink}, NewInterrupt())
			if e != nil {
				t.Fatalf("runProcess: %v", e)
			}
			if result.exitCode != testCase.code {
				t.Errorf("exitCode = %d, want %d", result.exitCode, testCase.code)
			}
			if out.String() != testCase.stdout || errorBuffer.String() != testCase.stderr {
				t.Errorf("stdout = %q, stderr = %q", out.String(), errorBuffer.String())
			}
			if result.canceled || result.sinkError != nil {
				t.Errorf("canceled = %v, sinkErr = %v", result.canceled, result.sinkError)
			}
			if result.end.Before(result.start) {
				t.Errorf("end が start より前")
			}
		})
	}
}

func TestRunProcessDirAndEnv(t *testing.T) {
	program := shProgram(t)
	w, dir := testWorkDir(t)
	nested := filepath.Join(dir, "sub")
	if err := os.Mkdir(nested, 0o777); err != nil {
		t.Fatal(err)
	}
	var out collector
	result, e := runProcess(w, processInput{program: program, args: []string{"-c", "pwd; echo $X"}, dir: nested, env: append(os.Environ(), "X=val"), stdout: out.sink, stderr: (&collector{}).sink}, NewInterrupt())
	if e != nil || result.exitCode != 0 {
		t.Fatalf("runProcess: %v", e)
	}
	real, _ := filepath.EvalSymlinks(nested)
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("出力 = %q", out.String())
	}
	if got, _ := filepath.EvalSymlinks(lines[0]); got != real {
		t.Errorf("pwd = %q, want %q", lines[0], real)
	}
	if lines[1] != "val" {
		t.Errorf("X = %q", lines[1])
	}
}

func TestRunProcessStdinIsNull(t *testing.T) {
	program := shProgram(t)
	w, dir := testWorkDir(t)
	var out collector
	result, e := runProcess(w, processInput{program: program, args: []string{"-c", "cat; echo end"}, dir: dir, env: os.Environ(), stdout: out.sink, stderr: (&collector{}).sink}, NewInterrupt())
	if e != nil || result.exitCode != 0 {
		t.Fatalf("runProcess: %v", e)
	}
	if out.String() != "end\n" {
		t.Errorf("stdout = %q", out.String())
	}
}

func TestRunProcessWorkingDirNotFound(t *testing.T) {
	program := shProgram(t)
	w, dir := testWorkDir(t)
	_, e := runProcess(w, processInput{program: program, dir: filepath.Join(dir, "missing"), configFile: "fiisa.yml", stdout: (&collector{}).sink, stderr: (&collector{}).sink}, NewInterrupt())
	if e == nil || e.Code != CodeWorkingDirNotFound {
		t.Fatalf("e = %v, want code %d", e, CodeWorkingDirNotFound)
	}
	if e.Detail != "missing" {
		t.Errorf("Detail = %q", e.Detail)
	}
}

func TestRunProcessStartFailed(t *testing.T) {
	w, dir := testWorkDir(t)
	p := filepath.Join(dir, "not-exe")
	if err := os.WriteFile(p, []byte("x"), 0o666); err != nil {
		t.Fatal(err)
	}
	_, e := runProcess(w, processInput{program: &program{path: p, display: "not-exe"}, dir: dir, stdout: (&collector{}).sink, stderr: (&collector{}).sink}, NewInterrupt())
	if e == nil || e.Code != CodeProcessStartFailed {
		t.Fatalf("e = %v, want code %d", e, CodeProcessStartFailed)
	}
}

func TestRunProcessSinkError(t *testing.T) {
	program := shProgram(t)
	w, dir := testWorkDir(t)
	failing := func([]byte) error { return errors.New("disk full") }
	result, e := runProcess(w, processInput{program: program, args: []string{"-c", "echo x; exec sleep 30"}, dir: dir, env: os.Environ(), stdout: failing, stderr: (&collector{}).sink}, NewInterrupt())
	if e != nil {
		t.Fatalf("runProcess: %v", e)
	}
	if result.sinkError == nil || result.sinkError.Error() != "disk full" {
		t.Errorf("sinkErr = %v", result.sinkError)
	}
	if result.end.Sub(result.start) > stopGrace {
		t.Errorf("強制終了されていない")
	}
}

func TestStartError(t *testing.T) {
	e := startError(processInput{program: &program{display: "bin/x"}}, errors.New("boom"))
	if e.Code != CodeProcessStartFailed || e.Err.Error() != MessageProcessStartFailed {
		t.Errorf("e = %+v", e)
	}
	if !strings.Contains(e.Detail, "bin/x") {
		t.Errorf("Detail = %q", e.Detail)
	}
}

func TestResolveProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("実行権限の検証は Unix のみ")
	}
	w, dir := testWorkDir(t)
	program := filepath.Join(dir, "ok.sh")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	notRunnable := filepath.Join(dir, "noexec.sh")
	if err := os.WriteFile(notRunnable, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o777); err != nil {
		t.Fatal(err)
	}
	f := &configFile{dir: dir, source: &sourceFile{absolutePath: filepath.Join(dir, "fiisa.yml"), display: "fiisa.yml"}}
	tests := []struct {
		name string
		run  string
		code int
		path string
	}{
		{"相対パス", "./ok.sh", 0, program},
		{"存在しない", "./missing", CodeProgramNotFound, ""},
		{"実行権限なし", "./noexec.sh", CodeProgramNotExecutable, ""},
		{"ディレクトリ", "./d", CodeProgramNotExecutable, ""},
		{"PATH 解決", "sh", 0, ""},
		{"PATH 解決の失敗", "fiisa-no-such-command-x", CodeProgramNotFoundInPath, ""},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			s := &Step{Name: "s", Run: []string{testCase.run}, file: f}
			got, e := resolveProgram(w, s)
			if testCase.code != 0 {
				if e == nil || e.Code != testCase.code {
					t.Fatalf("e = %v, want code %d", e, testCase.code)
				}
				return
			}
			if e != nil {
				t.Fatalf("e = %v", e)
			}
			if testCase.path != "" && got.path != testCase.path {
				t.Errorf("path = %q, want %q", got.path, testCase.path)
			}
		})
	}
}

func (c *collector) sink(b []byte) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.buffer = append(c.buffer, b...)
	return nil
}

func testWorkDir(t *testing.T) (*WorkDir, string) {
	t.Helper()
	dir := t.TempDir()
	return &WorkDir{Root: filepath.Join(dir, ".fiisa", "x"), RootDir: dir, rootName: "fiisa.yml"}, dir
}

func shProgram(t *testing.T) *program {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh を前提とする")
	}
	p, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh が見つからない")
	}
	return &program{path: p, display: p}
}
