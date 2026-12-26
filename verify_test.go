package fiisa

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestVerify(t *testing.T) {
	binaryDir := t.TempDir()
	tool := "verifytool"
	if runtime.GOOS == "windows" {
		tool = "verifytool.exe"
	}
	if err := os.WriteFile(filepath.Join(binaryDir, tool), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binaryDir)
	t.Setenv("VERIFY_SET", "v")
	t.Setenv("VERIFY_EMPTY", "")
	os.Unsetenv("VERIFY_UNSET")

	cases := []struct {
		name   string
		config Config
		detail string
		stderr string
	}{
		{"no restriction", Config{}, "", ""},
		{"all match", Config{OS: []string{"plan9", runtime.GOOS}, Arch: []string{runtime.GOARCH}, Env: []string{"VERIFY_SET"}, Tools: []string{"verifytool"}}, "", ""},
		{"all mismatch in order", Config{
			OS:    []string{"plan9", "aix"},
			Arch:  []string{"mips"},
			Env:   []string{"VERIFY_UNSET", "VERIFY_EMPTY"},
			Tools: []string{"verify-missing"},
		}, "5 mismatches",
			"verify: os: " + runtime.GOOS + " is not in [plan9, aix]\n" +
				"verify: arch: " + runtime.GOARCH + " is not in [mips]\n" +
				"verify: env: VERIFY_UNSET is not set\n" +
				"verify: env: VERIFY_EMPTY is empty\n" +
				"verify: tools: verify-missing is not found in PATH\n"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var out, errorBuffer bytes.Buffer
			e := Verify(&testCase.config, NewTerminal(&out, &errorBuffer))
			if errorBuffer.String() != testCase.stderr {
				t.Errorf("stderr = %q, want %q", errorBuffer.String(), testCase.stderr)
			}
			if testCase.detail == "" {
				if e != nil {
					t.Errorf("e = %+v", e)
				}
				return
			}
			if e == nil || e.Code != CodeVerifyFailed || e.Detail != testCase.detail {
				t.Errorf("e = %+v", e)
			}
		})
	}
}

func TestVerifyRelativePathEntry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix のみ")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "verifydot"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("PATH", ".")
	var out, errorBuffer bytes.Buffer
	Verify(&Config{Tools: []string{"verifydot"}}, NewTerminal(&out, &errorBuffer))
	want := "verify: tools: verifydot is found only in a relative PATH entry\n"
	if errorBuffer.String() != want {
		t.Errorf("stderr = %q, want %q", errorBuffer.String(), want)
	}
}

func TestEnvLookup(t *testing.T) {
	t.Setenv("VERIFY_Mixed", "v")
	if v, ok := envLookup("VERIFY_Mixed"); !ok || v != "v" {
		t.Errorf("envLookup(VERIFY_Mixed) = %q %v", v, ok)
	}
	_, ok := envLookup("VERIFY_MIXED")
	if ok != (runtime.GOOS == "windows") {
		t.Errorf("envLookup(VERIFY_MIXED) ok = %v", ok)
	}
}
