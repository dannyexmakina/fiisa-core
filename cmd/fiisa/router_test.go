package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dannyexmakina/fiisa-core"
)

type result struct {
	code             int
	out, errorOutput string
}

func TestVersion(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"--version", "foo"}, {"--version", "--config="}} {
		if r := run(t, args...); r.code != 0 || r.out != "fiisa "+fiisa.Version+"\n" || r.errorOutput != "" {
			t.Errorf("%v: %+v", args, r)
		}
	}
	for _, args := range [][]string{{"run", "--version"}, {"-v"}} {
		if r := run(t, args...); r.code != fiisa.CodeInvalidFlag {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

func TestHelp(t *testing.T) {
	root := run(t, "--help")
	if root.code != 0 || !strings.Contains(root.out, "Usage:") || root.errorOutput != "" {
		t.Fatalf("%+v", root)
	}
	if strings.Contains(root.out, "\n  help ") || strings.Contains(root.out, "__complete") || strings.Contains(root.out, "completion") {
		t.Fatalf("disabled commands listed: %s", root.out)
	}
	for _, args := range [][]string{{}, {"-h", "x=1", "--config="}} {
		if r := run(t, args...); r.code != 0 || r.out != root.out || r.errorOutput != "" {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if r := run(t, "cache", "prune", "--help"); r.code != 0 || !strings.Contains(r.out, "prune [--all | <step>...]") {
		t.Errorf("%+v", r)
	}
}

func TestUnknownCommand(t *testing.T) {
	usage := run(t, "--help").out
	for _, name := range []string{"__complete", "__completeNoDesc", "help", "completion", "a"} {
		r := run(t, name, "run", "")
		if r.code != fiisa.CodeUnknownCommand || r.out != usage || !strings.Contains(r.errorOutput, "unknown command: "+name+".") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := run(t, "cache"); r.code != 0 || !strings.Contains(r.out, "Usage:") {
		t.Errorf("%+v", r)
	}
	for _, name := range []string{"foo", "export", "import"} {
		if r := run(t, "cache", name); r.code != fiisa.CodeUnknownCommand || !strings.Contains(r.out, "Usage:") || !strings.Contains(r.errorOutput, "cache "+name) {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := run(t, "config"); r.code != 0 || !strings.Contains(r.out, "Usage:") || !strings.Contains(r.out, "verify") || !strings.Contains(r.out, "new") {
		t.Errorf("%+v", r)
	}
	for _, name := range []string{"foo", "status"} {
		if r := run(t, "config", name); r.code != fiisa.CodeUnknownCommand || !strings.Contains(r.out, "Usage:") || !strings.Contains(r.errorOutput, ": config "+name+".") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	for _, name := range []string{"verify", "new"} {
		if r := run(t, name); r.code != fiisa.CodeUnknownCommand || !strings.Contains(r.errorOutput, "unknown command: "+name+".") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	for _, flag := range []string{"--bogus", "--output=x"} {
		if r := run(t, flag); r.code != fiisa.CodeInvalidFlag {
			t.Errorf("%s: %+v", flag, r)
		}
	}
}

func TestArgumentChecks(t *testing.T) {
	cases := []struct {
		args   []string
		code   int
		detail string
	}{
		{[]string{"--config="}, 40, "--config"},
		{[]string{"config", "verify", "-c", ""}, 40, "--config"},
		{[]string{"run", "--output=x"}, 2, "unknown flag: --output"},
		{[]string{"config", "verify", "--config=", "x"}, 40, "--config"},
		{[]string{"run", "--dir="}, 40, "--dir"},
		{[]string{"cache", "status", "-d", ""}, 40, "--dir"},
		{[]string{"config", "verify", "x"}, 43, "config verify: accepts no arguments, received 1"},
		{[]string{"config", "new", "x"}, 43, "config new: accepts no arguments, received 1"},
		{[]string{"cache", "status", "x"}, 43, "cache status: accepts no arguments, received 1"},
		{[]string{"cache", "prune", "--all", "a"}, 43, "cache prune: accepts no arguments with --all, received 1"},
	}
	for _, c := range cases {
		r := run(t, c.args...)
		if r.code != c.code || !strings.Contains(r.errorOutput, ": "+c.detail+".\n") {
			t.Errorf("%v: %+v", c.args, r)
		}
	}
}

func TestCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh を使う")
	}
	file := writeConfigName(t)
	if r := run(t, "run", "--config", file, "b"); r.code != 0 || !strings.Contains(r.errorOutput, "- b: succeeded ") || strings.Contains(r.errorOutput, "- a:") {
		t.Fatalf("%+v", r)
	}
	if r := run(t, "run", "--config", file, "x"); r.code != fiisa.CodeStepNotFound {
		t.Fatalf("%+v", r)
	}
	if r := run(t, "config", "verify", "--config", file); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := run(t, "config", "verify", "-c", file); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	t.Chdir(t.TempDir())
	if r := run(t, "config", "new"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat("fiisa.yml"); err != nil {
		t.Fatal(err)
	}
	if r := run(t, "cache", "status", "--config", file); r.code != 0 || !strings.Contains(r.out, "config: fiisa.yml") {
		t.Fatalf("%+v", r)
	}
	if r := run(t, "cache", "prune", "--config", file, "a", "x"); r.code != 0 || !strings.Contains(r.out, "total: ") {
		t.Fatalf("%+v", r)
	}
	if r := run(t, "cache", "prune", "--config", file, "--all"); r.code != 0 || !strings.Contains(r.out, "total: ") {
		t.Fatalf("%+v", r)
	}
}

func TestCacheRootFlag(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh を使う")
	}
	file := writeConfigName(t)
	current := t.TempDir()
	t.Chdir(current)
	for _, flag := range []string{"--dir", "-d"} {
		if r := run(t, "run", "--config", file, flag, "c", "a"); r.code != 0 || !strings.Contains(r.errorOutput, "- a: succeeded ") {
			t.Fatalf("%s: %+v", flag, r)
		}
		if r := run(t, "cache", "status", "--config", file, flag, "c"); r.code != 0 || !strings.Contains(r.out, "\n- a: ") {
			t.Fatalf("%s: %+v", flag, r)
		}
		if r := run(t, "run", "--config", file, flag, "c", "a"); r.code != 0 || !strings.Contains(r.errorOutput, "- a: skipped ") {
			t.Fatalf("%s: %+v", flag, r)
		}
		if r := run(t, "cache", "prune", "--config", file, flag, "c", "a"); r.code != 0 || !strings.Contains(r.out, "- a: ") {
			t.Fatalf("%s: %+v", flag, r)
		}
	}
	if locks, _ := filepath.Glob(filepath.Join(current, "c", ".fiisa", "*", "lock")); len(locks) != 1 {
		t.Fatalf("locks = %q", locks)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(file), ".fiisa")); !os.IsNotExist(err) {
		t.Fatalf(".fiisa created: %v", err)
	}
	if r := run(t, "cache", "status", "--config", file); r.code != 0 || strings.Contains(r.out, "\n- a: ") {
		t.Fatalf("default: %+v", r)
	}
}

func TestConfigNotFound(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none.yml")
	for _, args := range [][]string{{"run"}, {"config", "verify"}, {"cache", "status"}, {"cache", "prune"}} {
		if r := run(t, append(args, "--config", missing)...); r.code != fiisa.CodeConfigFileNotFound {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

func run(t *testing.T, args ...string) result {
	t.Helper()
	var out, errorBuffer bytes.Buffer
	code := execute(args, fiisa.NewTerminal(&out, &errorBuffer), fiisa.NewInterrupt())
	return result{code, out.String(), errorBuffer.String()}
}

func writeConfigName(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "fiisa.yml")
	text := `version: 1
requirement:
  tools: [sh]
steps:
  - name: a
    description: first
    run: [sh, -c, "echo a-out"]
  - name: b
    run: [sh, -c, "echo b-out"]
`
	if err := os.WriteFile(file, []byte(text), 0o666); err != nil {
		t.Fatal(err)
	}
	return file
}
