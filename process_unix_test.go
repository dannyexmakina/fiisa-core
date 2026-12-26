//go:build !windows

package fiisa

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRunProcessSignalExitCode(t *testing.T) {
	program := shProgram(t)
	w, dir := testWorkDir(t)
	tests := []struct {
		name         string
		signalNumber syscall.Signal
	}{
		{"TERM", syscall.SIGTERM},
		{"KILL", syscall.SIGKILL},
		{"USR1", syscall.SIGUSR1},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			script := "kill -" + testCase.name + " $$"
			result, e := runProcess(w, processInput{program: program, args: []string{"-c", script}, dir: dir, env: os.Environ(), stdout: (&collector{}).sink, stderr: (&collector{}).sink}, NewInterrupt())
			if e != nil {
				t.Fatalf("runProcess: %v", e)
			}
			if want := 128 + int(testCase.signalNumber); result.exitCode != want {
				t.Errorf("exitCode = %d, want %d", result.exitCode, want)
			}
		})
	}
}

func TestRunProcessInterrupt(t *testing.T) {
	program := shProgram(t)
	w, dir := testWorkDir(t)
	interrupt := NewInterrupt()
	go func() {
		time.Sleep(200 * time.Millisecond)
		interrupt.signal()
	}()
	result, e := runProcess(w, processInput{program: program, args: []string{"-c", "sleep 30"}, dir: dir, env: os.Environ(), stdout: (&collector{}).sink, stderr: (&collector{}).sink}, interrupt)
	if e != nil {
		t.Fatalf("runProcess: %v", e)
	}
	if !result.canceled {
		t.Errorf("canceled = false")
	}
	if result.exitCode != 128+int(syscall.SIGTERM) {
		t.Errorf("exitCode = %d", result.exitCode)
	}
}

func TestRunProcessSecondInterruptKills(t *testing.T) {
	program := shProgram(t)
	w, dir := testWorkDir(t)
	interrupt := NewInterrupt()
	go func() {
		time.Sleep(300 * time.Millisecond)
		interrupt.signal()
		time.Sleep(200 * time.Millisecond)
		interrupt.signal()
	}()
	start := time.Now()
	result, e := runProcess(w, processInput{program: program, args: []string{"-c", "trap '' TERM; sleep 30"}, dir: dir, env: os.Environ(), stdout: (&collector{}).sink, stderr: (&collector{}).sink}, interrupt)
	if e != nil {
		t.Fatalf("runProcess: %v", e)
	}
	if time.Since(start) >= stopGrace {
		t.Errorf("2 回目の受信で即時に終了していない")
	}
	if !result.canceled || result.exitCode != 128+int(syscall.SIGKILL) {
		t.Errorf("canceled = %v, exitCode = %d", result.canceled, result.exitCode)
	}
}

func TestRunProcessKillsRemainingGroup(t *testing.T) {
	program := shProgram(t)
	w, dir := testWorkDir(t)
	var out collector
	start := time.Now()
	result, e := runProcess(w, processInput{program: program, args: []string{"-c", "sleep 30 & echo $!"}, dir: dir, env: os.Environ(), stdout: out.sink, stderr: (&collector{}).sink}, NewInterrupt())
	if e != nil {
		t.Fatalf("runProcess: %v", e)
	}
	if time.Since(start) >= 10*time.Second {
		t.Errorf("残ったプロセスが強制終了されていない")
	}
	if result.exitCode != 0 {
		t.Errorf("exitCode = %d", result.exitCode)
	}
	pid := strings.TrimSpace(out.String())
	if pid == "" {
		t.Fatal("pid が出力されていない")
	}
	if err := exec.Command("kill", "-0", pid).Run(); err == nil {
		t.Errorf("プロセス %s が残っている", pid)
	}
}

func TestProcessGroupNoProcess(t *testing.T) {
	command := exec.Command("true")
	setProcessAttributes(command)
	if err := command.Run(); err != nil {
		t.Fatal(err)
	}
	g, e := afterStart(command)
	if e != nil {
		t.Fatal(e)
	}
	if err := g.stop(); err != nil {
		t.Errorf("terminate = %v", err)
	}
	if err := g.kill(); err != nil {
		t.Errorf("kill = %v", err)
	}
	g.close()
}

func TestSetProcessAttributes(t *testing.T) {
	command := exec.Command("true")
	setProcessAttributes(command)
	if command.SysProcAttr == nil || !command.SysProcAttr.Setpgid {
		t.Errorf("Setpgid が設定されていない")
	}
}

func TestKillAction(t *testing.T) {
	if killAction != "kill process group" {
		t.Errorf("killOperation = %q", killAction)
	}
}

func TestRunProcessOutputNotClosed(t *testing.T) {
	program := shProgram(t)
	tests := []struct {
		name string
		args []string
		want bool
	}{
		{"プロセスグループの外のプロセスが出力を保持", []string{"-c", "set -m; sleep 3 & echo x"}, true},
		{"出力を保持しない", []string{"-c", "set -m; sleep 3 >/dev/null 2>&1 & echo x"}, false},
		{"背景ジョブなし", []string{"-c", "echo x"}, false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			w, dir := testWorkDir(t)
			out := &collector{}
			start := time.Now()
			result, e := runProcess(w, processInput{program: program, args: testCase.args, dir: dir, env: os.Environ(), stdout: out.sink, stderr: (&collector{}).sink}, NewInterrupt())
			if e != nil {
				t.Fatalf("runProcess: %v", e)
			}
			if result.outputOpen != testCase.want {
				t.Errorf("outputOpen = %v, want %v", result.outputOpen, testCase.want)
			}
			if result.sinkError != nil {
				t.Errorf("sinkError = %v", result.sinkError)
			}
			if elapsed := time.Since(start); elapsed > outputCloseWait+time.Second {
				t.Errorf("elapsed = %v", elapsed)
			}
		})
	}
}
