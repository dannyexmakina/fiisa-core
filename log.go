package fiisa

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const eventLogFileName = "events.jsonl"

const runIDSeparator = "-"

const runIDTimeLayout = "20060102T150405"

type event struct {
	DurationMilliseconds *int64 `json:"duration_ms,omitempty"`
	Event                string `json:"event"`
	ExitCode             *int   `json:"exit_code,omitempty"`
	Footprint            string `json:"footprint,omitempty"`
	Step                 string `json:"step,omitempty"`
	Time                 string `json:"time"`
}

type eventLog struct {
	f      *os.File
	failed bool
	start  time.Time
}

func canonicalJSON(v any) []byte {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte(Newline))
}

func runID(now time.Time) string {
	return now.UTC().Format(runIDTimeLayout) + runIDSeparator + RandomSuffix(6)
}

func openEventLog(w *WorkDir, now time.Time) *eventLog {
	l := &eventLog{start: now}
	if err := os.MkdirAll(w.LogsDir(), 0o777); err != nil {
		l.failed = true
		return l
	}
	for {
		dir := filepath.Join(w.LogsDir(), runID(now))
		err := os.Mkdir(dir, 0o777)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			l.failed = true
			return l
		}
		f, err := os.OpenFile(filepath.Join(dir, eventLogFileName), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o666)
		if err != nil {
			l.failed = true
			return l
		}
		l.f = f
		return l
	}
}

func (l *eventLog) write(event event) {
	if l == nil || l.f == nil {
		return
	}
	line := append(canonicalJSON(event), '\n')
	if _, err := l.f.Write(line); err != nil {
		l.failed = true
	}
}

func (l *eventLog) close() {
	if l != nil && l.f != nil {
		if err := l.f.Close(); err != nil {
			l.failed = true
		}
		l.f = nil
	}
}

func int64Pointer(v int64) *int64 { return &v }

func intPointer(v int) *int { return &v }
