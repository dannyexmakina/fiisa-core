package fiisa

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

var HashPattern = regexp.MustCompile(hashExpression)

const timeLayout = "2006-01-02T15:04:05.000Z07:00"

const hashExpression = `^[0-9a-f]{8}-[0-9a-f]{4}-8[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`

const sizeUnitSeparator = " "

const successCode = "0"

func FormatTime(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format(timeLayout)
}

func InterruptedError() *Error {
	return &Error{Code: CodeInterrupted, Err: errors.New(MessageInterrupted), Hint: HintsFor(CodeInterrupted)}
}

func LimitError(size, limit int64, configFile string) *Error {
	return &Error{Code: CodeCacheLimit, Err: errors.New(MessageCacheLimit), Detail: DetailCacheLimit(FormatSize(size), FormatSize(limit)), Hint: HintsFor(CodeCacheLimit, hintKeyFile, configFile)}
}

func FormatSize(n int64) string {
	units := []string{unitBytes, unitKilobytes, unitMegabytes, unitGigabytes, unitTerabytes}
	v := float64(n)
	for i, u := range units {
		r := math.Round(v*10) / 10
		if r < 1024 || i == len(units)-1 {
			return strconv.FormatFloat(r, 'f', 1, 64) + sizeUnitSeparator + u
		}
		v /= 1024
	}
	return ""
}

func (w *WorkDir) isSkippable(dir string) (bool, *Error) {
	p := filepath.Join(dir, CodeFileName)
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		d := w.Display(p)
		return false, &Error{Code: CodeCacheReadFailed, Err: errors.New(MessageCacheReadFailed), Detail: DetailOSError(d, err), Hint: HintsFor(CodeCacheReadFailed, HintKeyPath, d)}
	}
	if string(b) != successCode {
		return false, nil
	}
	for _, name := range []string{StdoutFileName, StderrFileName} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return false, nil
		}
	}
	return true, nil
}
