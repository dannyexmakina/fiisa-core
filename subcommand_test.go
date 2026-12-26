package fiisa

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolveSubcommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("実行権限の付与は Unix のみ")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fiisa-x"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	got, e := resolveSubcommand("x")
	if e != nil {
		t.Fatalf("e = %v", e)
	}
	if got.path != filepath.Join(dir, "fiisa-x") {
		t.Errorf("path = %q", got.path)
	}
	_, e = resolveSubcommand("missing")
	if e == nil || e.Code != CodeSubcommandNotFound || e.Err.Error() != MessageSubcommandNotFound || e.Detail != "missing" {
		t.Fatalf("e = %+v", e)
	}
	if len(e.Hint) != 1 || e.Hint[0] != "Install the subcommand for missing and add its directory to PATH." {
		t.Errorf("Hint = %q", e.Hint)
	}
}

func TestSubcommandArgs(t *testing.T) {
	subcommandProgram := &program{path: "/p/fiisa-x"}
	previous := &previousReference{name: "a", dir: filepath.Join("w", "a")}
	tests := []struct {
		name     string
		previous *previousReference
		want     []string
	}{
		{"no previous", nil, []string{"--current", "s", "--cachedir", "w"}},
		{"previous", previous, []string{"--current", "s", "--prev", "a", "--cachedir", "w"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotProgram, gotArgs := subcommandArgs(subcommandProgram, filepath.Join("w", "s"), tt.previous)
			if gotProgram != subcommandProgram {
				t.Errorf("exe = %v", gotProgram)
			}
			if strings.Join(gotArgs, " ") != strings.Join(tt.want, " ") {
				t.Errorf("args = %q, want %q", gotArgs, tt.want)
			}
		})
	}
}
