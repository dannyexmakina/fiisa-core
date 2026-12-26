package core

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dannyexmakina/fiisa-core"
)

const config = `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    run: [sh, -c, "echo a-out"]
`

func TestRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh を使う")
	}
	file := writeConfigName(t)
	var out, errorBuffer bytes.Buffer
	e := Run(file, "", nil, fiisa.NewTerminal(&out, &errorBuffer), fiisa.NewInterrupt())
	if e != nil {
		t.Fatalf("%v", e)
	}
	if out.Len() != 0 || !strings.Contains(errorBuffer.String(), "- a: succeeded ") {
		t.Errorf("stdout = %q, stderr = %q", out.String(), errorBuffer.String())
	}
}

func TestRunValidatesArgs(t *testing.T) {
	file := writeConfigName(t)
	var out, errorBuffer bytes.Buffer
	e := Run(file, "", []string{"x"}, fiisa.NewTerminal(&out, &errorBuffer), fiisa.NewInterrupt())
	if e == nil || e.Code != fiisa.CodeStepNotFound {
		t.Fatalf("got %v", e)
	}
}

func TestRunConfigNotFound(t *testing.T) {
	var out, errorBuffer bytes.Buffer
	e := Run(filepath.Join(t.TempDir(), "none.yml"), "", nil, fiisa.NewTerminal(&out, &errorBuffer), fiisa.NewInterrupt())
	if e == nil || e.Code != fiisa.CodeConfigFileNotFound {
		t.Fatalf("got %v", e)
	}
}

func writeConfigName(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fiisa.yml")
	if err := os.WriteFile(path, []byte(config), 0o666); err != nil {
		t.Fatal(err)
	}
	return path
}
