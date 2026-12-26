package fiisa

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestStepNameHelpers(t *testing.T) {
	for _, s := range []string{"a:b", "a:", ":a"} {
		if ValidStepName(s) {
			t.Errorf("ValidStepName(%q) = true", s)
		}
	}
	if !hasStepPrefix("STEP_A") || hasStepPrefix("XSTEP_") {
		t.Error("hasStepPrefix")
	}
	if got := hasStepPrefix("step_a"); got != (runtime.GOOS == "windows") {
		t.Errorf("hasStepPrefix(step_a) = %v", got)
	}
}

func TestStepOnError(t *testing.T) {
	dir := t.TempDir()
	configWrite(t, dir, map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    onerror: skip\n  - name: b\n    run: [sh]\n    onerror: \"stop\"\n  - name: c\n    run: [sh]\n"})
	d, e := LoadConfig(filepath.Join(dir, "fiisa.yml"))
	if e != nil {
		t.Fatalf("unexpected error: %v", e)
	}
	for name, want := range map[string]string{"a": "skip", "b": "stop", "c": ""} {
		s, _ := d.StepByName(name)
		if s.OnError != want {
			t.Errorf("%s: onerror = %q, want %q", name, s.OnError, want)
		}
	}
}

func TestStepSubcommandOverwrite(t *testing.T) {
	dir := t.TempDir()
	configWrite(t, dir, map[string]string{"fiisa.yml": configHead + "prerun:\n  - name: p\n    run: [sh]\nsteps:\n  - name: a\n    run: [sh]\n    subcommand: http\n    overwrite: true\n    args: [$code, $stdout, $$z]\n  - name: b\n    run: [sh]\n    overwrite: \"false\"\n  - name: c\n    run: [sh]\n"})
	d, e := LoadConfig(filepath.Join(dir, "fiisa.yml"))
	if e != nil {
		t.Fatalf("unexpected error: %v", e)
	}
	a, _ := d.StepByName("a")
	if a.Subcommand != "http" || !a.Overwrite {
		t.Errorf("a: subcommand %q overwrite %v", a.Subcommand, a.Overwrite)
	}
	b, _ := d.StepByName("b")
	c, _ := d.StepByName("c")
	if b.Overwrite || c.Overwrite || c.Subcommand != "" {
		t.Error("b, c: overwrite must be false and subcommand empty")
	}
}

func TestArgumentReference(t *testing.T) {
	previous := map[string]bool{"$stdout": true, "$stderr": true, "$code": true, "$x.stdout": false, "$$code": false, "exit": false}
	for a, want := range previous {
		if got := IsPreviousReference(a); got != want {
			t.Errorf("IsPreviousReference(%q) = %v", a, got)
		}
	}
}
