package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dannyexmakina/fiisa-core"
)

func TestConfigNew(t *testing.T) {
	t.Chdir(t.TempDir())
	if e := ConfigNew(); e != nil {
		t.Fatalf("%v", e)
	}
	b, err := os.ReadFile(newFileName)
	if err != nil || string(b) != skeleton {
		t.Fatalf("got %q %v", b, err)
	}
	if _, e := fiisa.LoadConfig(""); e != nil {
		t.Fatalf("%v", e)
	}
}

func TestConfigNewExists(t *testing.T) {
	directory := t.TempDir()
	t.Chdir(directory)
	os.WriteFile(newFileName, []byte("x"), 0o666)
	e := ConfigNew()
	if e == nil || e.Code != fiisa.CodeConfigFileExists {
		t.Fatalf("got %v", e)
	}
	b, _ := os.ReadFile(filepath.Join(directory, newFileName))
	if string(b) != "x" {
		t.Fatalf("got %q", b)
	}
}

func TestConfigNewCreateFailed(t *testing.T) {
	directory := t.TempDir()
	t.Chdir(directory)
	os.Chmod(directory, 0o555)
	t.Cleanup(func() { os.Chmod(directory, 0o755) })
	if e := ConfigNew(); e == nil || e.Code != fiisa.CodeConfigFileCreateFailed {
		t.Fatalf("got %v", e)
	}
}
