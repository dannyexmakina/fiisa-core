package fiisa

import (
	"bytes"
	"errors"
	"testing"
)

type failWriter struct{ n int }

func TestFormatSeconds(t *testing.T) {
	tests := []struct {
		milliseconds int64
		want         string
	}{
		{0, "0.000s"},
		{1, "0.001s"},
		{103, "0.103s"},
		{999, "0.999s"},
		{1000, "1.000s"},
		{1204, "1.204s"},
		{60000, "60.000s"},
	}
	for _, testCase := range tests {
		if got := formatSeconds(testCase.milliseconds); got != testCase.want {
			t.Errorf("formatSeconds(%d) = %q, want %q", testCase.milliseconds, got, testCase.want)
		}
	}
}

func (w *failWriter) Write(b []byte) (int, error) {
	w.n++
	return 0, errors.New("broken pipe")
}

func TestTerminalStopsAfterWriteError(t *testing.T) {
	failingWriter := &failWriter{}
	var errorBuffer bytes.Buffer
	terminal := NewTerminal(failingWriter, &errorBuffer)
	terminal.Stdout([]byte("a"))
	terminal.Stdout([]byte("b"))
	terminal.Stderr([]byte("c"))
	if failingWriter.n != 1 {
		t.Errorf("writes to stdout = %d, want 1", failingWriter.n)
	}
	if errorBuffer.Len() != 0 {
		t.Errorf("stderr = %q, want empty", errorBuffer.String())
	}
}

func TestTerminalLines(t *testing.T) {
	tests := []struct {
		name  string
		write func(*Terminal)
		want  string
	}{
		{"started", func(t *Terminal) {
			t.started("fiisa.yml", ".fiisa/2c70e12b-7a06-86f9-a279-f427c7b38e73", "2026-12-20T14:30:52.481Z")
		}, "config: fiisa.yml\ndir: .fiisa/2c70e12b-7a06-86f9-a279-f427c7b38e73\nstarted: 2026-12-20T14:30:52.481Z\n"},
		{"succeeded", func(t *Terminal) { t.stateLine("parse", "succeeded", 1204) }, "- parse: succeeded 1.204s\n"},
		{"skipped", func(t *Terminal) { t.stateLine("fetch", "skipped", 103) }, "- fetch: skipped 0.103s\n"},
		{"failed", func(t *Terminal) { t.stateLine("render", "failed", 312) }, "- render: failed 0.312s\n"},
		{"canceled", func(t *Terminal) { t.stateLine("render", "canceled", 5) }, "- render: canceled 0.005s\n"},
		{"stderr", func(t *Terminal) { t.processStderr([]byte("x\n")) }, "x\n"},
		{"stderr の末尾の改行なし", func(t *Terminal) { t.processStderr([]byte("x\ny")) }, "x\ny\n"},
		{"stderr が空", func(t *Terminal) { t.processStderr(nil) }, ""},
		{"finished", func(t *Terminal) { t.finished("2026-12-20T14:30:54.121Z", 1640) }, "finished: 2026-12-20T14:30:54.121Z\ntotal: 1.640s\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var out, errorBuffer bytes.Buffer
			testCase.write(NewTerminal(&out, &errorBuffer))
			if errorBuffer.String() != testCase.want {
				t.Errorf("got %q, want %q", errorBuffer.String(), testCase.want)
			}
			if out.Len() != 0 {
				t.Errorf("stdout = %q, want empty", out.String())
			}
		})
	}
}
