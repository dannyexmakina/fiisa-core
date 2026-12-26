package fiisa

import (
	"fmt"
	"io"
	"sync"
)

const configFormat = "config: %s\n"

const dirFormat = "dir: %s\n"

const startedFormat = "started: %s\n"

const stateLineFormat = "- %s: %s %s\n"

const finishedFormat = "finished: %s\n"

const totalFormat = "total: %s\n"

const secondsFormat = "%d.%03ds"

type Terminal struct {
	mutex  sync.Mutex
	out    io.Writer
	err    io.Writer
	broken bool
}

func NewTerminal(out, err io.Writer) *Terminal {
	return &Terminal{out: out, err: err}
}

func (t *Terminal) Stdout(b []byte) { t.write(t.out, b) }

func (t *Terminal) Stderr(b []byte) { t.write(t.err, b) }

func (t *Terminal) Errorf(format string, a ...any) { t.Stderr([]byte(fmt.Sprintf(format, a...))) }

func (t *Terminal) write(w io.Writer, b []byte) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if t.broken {
		return
	}
	if _, err := w.Write(b); err != nil {
		t.broken = true
	}
}

func formatSeconds(milliseconds int64) string {
	return fmt.Sprintf(secondsFormat, milliseconds/1000, milliseconds%1000)
}

func (t *Terminal) started(config, dir, time string) {
	t.Errorf(configFormat, config)
	t.Errorf(dirFormat, dir)
	t.Errorf(startedFormat, time)
}

func (t *Terminal) stateLine(name, state string, durationMilliseconds int64) {
	t.Errorf(stateLineFormat, name, state, formatSeconds(durationMilliseconds))
}

func (t *Terminal) processStderr(content []byte) {
	if len(content) == 0 {
		return
	}
	if content[len(content)-1] != '\n' {
		content = append(content, '\n')
	}
	t.Stderr(content)
}

func (t *Terminal) finished(time string, durationMilliseconds int64) {
	t.Errorf(finishedFormat, time)
	t.Errorf(totalFormat, formatSeconds(durationMilliseconds))
}
