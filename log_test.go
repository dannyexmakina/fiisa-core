package fiisa

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

func TestCanonicalJSON(t *testing.T) {
	tests := []struct {
		inputs any
		want   string
	}{
		{map[string]any{"b": 1, "a": "x"}, `{"a":"x","b":1}`},
		{"<a&b>", `"<a&b>"`},
		{[]string{}, `[]`},
		{map[string]string{}, `{}`},
	}
	for _, testCase := range tests {
		if got := string(canonicalJSON(testCase.inputs)); got != testCase.want {
			t.Errorf("canonicalJSON(%v) = %q, want %q", testCase.inputs, got, testCase.want)
		}
	}
}

func TestEventJSON(t *testing.T) {
	tests := []struct {
		name  string
		event event
		want  string
	}{
		{name: "run_started", event: event{Event: "run_started", Time: "2026-12-20T01:02:03.000Z"}, want: `{"event":"run_started","time":"2026-12-20T01:02:03.000Z"}`},
		{name: "running", event: event{Event: "running", Footprint: "f", Step: "render", Time: "t"}, want: `{"event":"running","footprint":"f","step":"render","time":"t"}`},
		{name: "succeeded", event: event{DurationMilliseconds: int64Pointer(2345), Event: "succeeded", ExitCode: intPointer(0), Footprint: "f", Step: "render", Time: "t"}, want: `{"duration_ms":2345,"event":"succeeded","exit_code":0,"footprint":"f","step":"render","time":"t"}`},
		{name: "duration_ms 0 は出力", event: event{DurationMilliseconds: int64Pointer(0), Event: "skipped", Step: "a<b>", Time: "t"}, want: `{"duration_ms":0,"event":"skipped","step":"a<b>","time":"t"}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := string(canonicalJSON(testCase.event)); got != testCase.want {
				t.Errorf("got %s, want %s", got, testCase.want)
			}
		})
	}
}

func TestEventLogWrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "events.jsonl")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	l := &eventLog{f: f}
	l.write(event{Event: "run_started", Time: "t1"})
	l.write(event{Event: "run_finished", Time: "t2", ExitCode: intPointer(1), DurationMilliseconds: int64Pointer(5)})
	l.close()
	l.close()
	l.write(event{Event: "x", Time: "t3"})
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"event\":\"run_started\",\"time\":\"t1\"}\n{\"duration_ms\":5,\"event\":\"run_finished\",\"exit_code\":1,\"time\":\"t2\"}\n"
	if string(b) != want {
		t.Errorf("got %q, want %q", b, want)
	}
	if l.failed {
		t.Error("failed = true")
	}
	var nilLog *eventLog
	nilLog.write(event{})
	nilLog.close()
}

func TestRunID(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 2, 3, 0, time.FixedZone("JST", 9*3600))
	id := runID(now)
	if !regexp.MustCompile(`^20261220T010203-[0-9]{6}$`).MatchString(id) {
		t.Errorf("runID = %q", id)
	}
}
