package fiisa

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

const emptySuffix = " is empty"

const listEnd = "]"

const mismatchLineFormat = "%s\n"

const notFoundInPathSuffix = " is not found in PATH"

const notInPrefix = " is not in ["

const notSetSuffix = " is not set"

const relativePathEntrySuffix = " is found only in a relative PATH entry"

const verifyOSPrefix = "verify: os: "

const verifyArchPrefix = "verify: arch: "

const verifyEnvPrefix = "verify: env: "

const verifyToolsPrefix = "verify: tools: "

func Verify(d *Config, terminal *Terminal) *Error {
	var mismatches []string
	if d.OS != nil && !ContainsString(d.OS, runtime.GOOS) {
		mismatches = append(mismatches, verifyOSPrefix+runtime.GOOS+notInPrefix+strings.Join(d.OS, listSeparator)+listEnd)
	}
	if d.Arch != nil && !ContainsString(d.Arch, runtime.GOARCH) {
		mismatches = append(mismatches, verifyArchPrefix+runtime.GOARCH+notInPrefix+strings.Join(d.Arch, listSeparator)+listEnd)
	}
	for _, n := range d.Env {
		v, ok := envLookup(n)
		switch {
		case !ok:
			mismatches = append(mismatches, verifyEnvPrefix+n+notSetSuffix)
		case v == "":
			mismatches = append(mismatches, verifyEnvPrefix+n+emptySuffix)
		}
	}
	for _, t := range d.Tools {
		_, err := exec.LookPath(t)
		switch {
		case errors.Is(err, exec.ErrDot):
			mismatches = append(mismatches, verifyToolsPrefix+t+relativePathEntrySuffix)
		case err != nil:
			mismatches = append(mismatches, verifyToolsPrefix+t+notFoundInPathSuffix)
		}
	}
	if len(mismatches) == 0 {
		return nil
	}
	for _, m := range mismatches {
		terminal.Errorf(mismatchLineFormat, m)
	}
	return &Error{Code: CodeVerifyFailed, Err: errors.New(MessageVerifyFailed), Detail: DetailMismatches(len(mismatches)), Hint: HintsFor(CodeVerifyFailed)}
}

func envLookup(name string) (string, bool) {
	if v, ok := os.LookupEnv(name); ok {
		return v, true
	}
	for _, keyValues := range os.Environ() {
		k, v, _ := strings.Cut(keyValues, envSeparator)
		if sameVariableName(k, name) {
			return v, true
		}
	}
	return "", false
}
