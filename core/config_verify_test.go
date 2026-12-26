package core

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/dannyexmakina/fiisa-core"
)

func TestConfigVerify(t *testing.T) {
	file := writeConfigName(t)
	var out, errorBuffer bytes.Buffer
	terminal := fiisa.NewTerminal(&out, &errorBuffer)
	if e := ConfigVerify(file, terminal); e != nil {
		t.Fatalf("%v", e)
	}
}

func TestVerifyConfigNotFound(t *testing.T) {
	file := filepath.Join(t.TempDir(), "none.yml")
	var out, errorBuffer bytes.Buffer
	terminal := fiisa.NewTerminal(&out, &errorBuffer)
	if e := ConfigVerify(file, terminal); e == nil || e.Code != fiisa.CodeConfigFileNotFound {
		t.Fatalf("got %v", e)
	}
}
