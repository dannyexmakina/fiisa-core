//go:build windows

package fiisa

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestSetProcessAttributesWindows(t *testing.T) {
	command := exec.Command("cmd")
	setProcessAttributes(command)
	want := uint32(windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_SUSPENDED)
	if command.SysProcAttr == nil || command.SysProcAttr.CreationFlags&want != want {
		t.Errorf("CreationFlags が設定されていない")
	}
}

func TestRunProcessWindowsExitCode(t *testing.T) {
	shell := commandProgram(t)
	dir := t.TempDir()
	w := &WorkDir{Root: filepath.Join(dir, ".fiisa", "x"), RootDir: dir, rootName: "fiisa.yml"}
	tests := []struct {
		name   string
		script string
		code   int
		stdout string
	}{
		{"成功", "echo out", 0, "out\r\n"},
		{"終了コード 3", "exit 3", 3, ""},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var out collector
			result, e := runProcess(w, processInput{program: shell, args: []string{"/c", testCase.script}, dir: dir, env: os.Environ(), stdout: out.sink, stderr: (&collector{}).sink}, NewInterrupt())
			if e != nil {
				t.Fatalf("runProcess: %v", e)
			}
			if result.exitCode != testCase.code {
				t.Errorf("exitCode = %d, want %d", result.exitCode, testCase.code)
			}
			if out.String() != testCase.stdout {
				t.Errorf("stdout = %q", out.String())
			}
		})
	}
}

func TestProcessGroupClosedKill(t *testing.T) {
	g := &processGroup{}
	if err := g.kill(); err != nil {
		t.Errorf("kill = %v", err)
	}
	g.close()
}

func TestKillActionWindows(t *testing.T) {
	if killAction != "TerminateJobObject" {
		t.Errorf("killOperation = %q", killAction)
	}
}

func commandProgram(t *testing.T) *program {
	t.Helper()
	p, err := exec.LookPath("cmd")
	if err != nil {
		t.Skip("cmd が見つからない")
	}
	return &program{path: p, display: p}
}
