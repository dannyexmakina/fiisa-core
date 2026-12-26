package fiisa

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

const configHead = "version: 1\nrequirement:\n  tools: [sh]\n"

func TestLoadConfigErrors(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		code  int
	}{
		{"yaml syntax", map[string]string{"fiisa.yml": "a: [b\n"}, CodeYAMLSyntaxError},
		{"unknown top", map[string]string{"fiisa.yml": configHead + "x: y\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeUnknownField},
		{"unknown in step", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    foo: b\n"}, CodeUnknownField},
		{"unknown in cache", map[string]string{"fiisa.yml": configHead + "cache:\n  size: 1B\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeUnknownField},
		{"type mismatch", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: [a]\n    run: [sh]\n"}, CodeTypeMismatch},
		{"top level not mapping", map[string]string{"fiisa.yml": "- a\n"}, CodeTypeMismatch},
		{"unsupported version", map[string]string{"fiisa.yml": "version: 2\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeUnsupportedVersion},
		{"newline in string", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    description: \"x\\ny\"\n    run: [sh]\n"}, CodeNewlineInString},
		{"missing steps", map[string]string{"fiisa.yml": "version: 1\n"}, CodeMissingRequiredField},
		{"missing version in empty file", map[string]string{"fiisa.yml": ""}, CodeMissingRequiredField},
		{"missing run", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n"}, CodeMissingRequiredField},
		{"invalid step name", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: A\n    run: [sh]\n"}, CodeInvalidStepName},
		{"double underscore", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a__b\n    run: [sh]\n"}, CodeInvalidStepName},
		{"invalid variable name", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    env:\n      1A: x\n"}, CodeInvalidVariableName},
		{"invalid requirement env", map[string]string{"fiisa.yml": "version: 1\nrequirement:\n  env: [A-B]\nsteps:\n  - name: a\n    run: [./x]\n"}, CodeInvalidVariableName},
		{"invalid tool name", map[string]string{"fiisa.yml": "version: 1\nrequirement:\n  tools: [a/b]\nsteps:\n  - name: a\n    run: [./x]\n"}, CodeInvalidToolName},
		{"invalid cache limit", map[string]string{"fiisa.yml": configHead + "cache:\n  limit: 10G\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeInvalidCacheLimit},
		{"cache limit overflow", map[string]string{"fiisa.yml": configHead + "cache:\n  limit: 99999999999TB\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeInvalidCacheLimit},
		{"absolute dir", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    dir: /tmp\n"}, CodeAbsolutePathNotAllowed},
		{"absolute glob", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    sources: [/a]\n"}, CodeAbsolutePathNotAllowed},
		{"backslash output", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    output: a\\b\n"}, CodeBackslashInPath},
		{"backslash glob", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    sources: [a\\b]\n"}, CodeBackslashInPath},
		{"dir outside root", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    dir: ../x\n"}, CodePathOutsideRoot},
		{"glob outside root", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    sources: [\"../*.go\"]\n"}, CodePathOutsideRoot},
		{"bad glob", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    sources: [\"a/[\"]\n"}, CodeInvalidGlobPattern},
		{"parent after wildcard", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    sources: [\"*/../a\"]\n"}, CodeParentReferenceAfterWildcard},
		{"empty program", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [\"\"]\n    args: [x]\n"}, CodeEmptyProgram},
		{"empty run array", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: []\n"}, CodeEmptyValueNotAllowed},
		{"invalid argument reference", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    args: [$x]\n"}, CodeInvalidArgumentReference},
		{"step-qualified reference channel", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    args: [$b.out]\n"}, CodeInvalidArgumentReference},
		{"step-qualified reference", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    args: [$B.stdout]\n"}, CodeInvalidArgumentReference},
		{"overwrite not boolean", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    overwrite: yes\n"}, CodeTypeMismatch},
		{"overwrite not scalar", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    overwrite: [true]\n"}, CodeTypeMismatch},
		{"onerror invalid value", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    onerror: continue\n"}, CodeTypeMismatch},
		{"onerror not scalar", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    onerror: [skip]\n"}, CodeTypeMismatch},
		{"onerror in prerun", map[string]string{"fiisa.yml": configHead + "prerun:\n  - name: p\n    run: [sh]\n    onerror: skip\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeUnknownField},
		{"subcommand not scalar", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    subcommand: [x]\n"}, CodeTypeMismatch},
		{"subcommand in prerun", map[string]string{"fiisa.yml": configHead + "prerun:\n  - name: p\n    run: [sh]\n    subcommand: x\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeUnknownField},
		{"overwrite in prerun", map[string]string{"fiisa.yml": configHead + "prerun:\n  - name: p\n    run: [sh]\n    overwrite: true\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeUnknownField},
		{"first prerun refers to exit", map[string]string{"fiisa.yml": configHead + "prerun:\n  - name: p\n    run: [sh]\n    args: [$code]\nsteps:\n  - name: a\n    run: [sh]\n"}, CodePreviousStepNotAvailable},
		{"generates is unknown", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    generates: [x]\n"}, CodeUnknownField},
		{"generates in prerun is unknown", map[string]string{"fiisa.yml": configHead + "prerun:\n  - name: p\n    run: [sh]\n    generates: [x]\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeUnknownField},
		{"includes is unknown", map[string]string{"fiisa.yml": configHead + "includes:\n  c: c.yml\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeUnknownField},
		{"reserved variable", map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    env:\n      STEP_X: y\n"}, CodeReservedVariableName},
		{"duplicate step name", map[string]string{"fiisa.yml": configHead + "prerun:\n  - name: a\n    run: [sh]\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeDuplicateStepName},
		{"duplicate requirement value", map[string]string{"fiisa.yml": "version: 1\nrequirement:\n  tools: [sh, sh]\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeDuplicateRequirementValue},
		{"undeclared tool", map[string]string{"fiisa.yml": "version: 1\nsteps:\n  - name: a\n    run: [sh]\n"}, CodeUndeclaredTool},
		{"env conflicts with requirement", map[string]string{"fiisa.yml": "version: 1\nrequirement:\n  tools: [sh]\n  env: [A]\nsteps:\n  - name: a\n    run: [sh]\n    env:\n      A: x\n"}, CodeEnvConflictsWithRequirement},
		{"first prerun refers to stdout", map[string]string{"fiisa.yml": configHead + "prerun:\n  - name: p\n    run: [sh]\n    args: [$stdout]\nsteps:\n  - name: a\n    run: [sh]\n"}, CodePreviousStepNotAvailable},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "root")
			configWrite(t, dir, testCase.files)
			_, e := LoadConfig(filepath.Join(dir, "fiisa.yml"))
			if e == nil {
				t.Fatalf("expected code %d, got nil", testCase.code)
			}
			if e.Code != testCase.code {
				t.Fatalf("code = %d, want %d (%v)", e.Code, testCase.code, e)
			}
		})
	}
}

func TestLoadConfigWindowsEnvCase(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows のみ")
	}
	dir := t.TempDir()
	configWrite(t, dir, map[string]string{"fiisa.yml": configHead + "steps:\n  - name: a\n    run: [sh]\n    env:\n      A: x\n      a: y\n"})
	_, e := LoadConfig(filepath.Join(dir, "fiisa.yml"))
	if e == nil || e.Code != CodeDuplicateEnvKey {
		t.Fatalf("got %v, want code %d", e, CodeDuplicateEnvKey)
	}
}

func TestLoadConfigSuccess(t *testing.T) {
	dir := t.TempDir()
	configWrite(t, dir, map[string]string{
		"fiisa.yml": "version: 1\ncache:\n  limit: 2KB\nrequirement:\n  tools: [sh, go]\n  os: [linux, darwin, windows]\nprerun:\n  - name: p1\n    run: [sh]\n  - name: p2\n    run: [go]\n    args: [$stdout]\nsteps:\n  - name: s1\n    description: d\n    run: [sh]\n    dir: sub\n    output: out/x.txt\n    sources: [\"**/*.go\", \"sub/../a\"]\n    args: [$$x]\n    env:\n      K: v\n  - name: s2\n    run: [./z]\n",
	})
	d, e := LoadConfig(filepath.Join(dir, "fiisa.yml"))
	if e != nil {
		t.Fatalf("unexpected error: %v", e)
	}
	names := func(list []*Step) []string {
		var out []string
		for _, s := range list {
			out = append(out, s.Name)
		}
		return out
	}
	if got, want := names(d.Prerun), []string{"p1", "p2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Prerun = %v, want %v", got, want)
	}
	if got, want := names(d.Steps), []string{"s1", "s2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Steps = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(d.Tools, []string{"sh", "go"}) {
		t.Errorf("Tools = %v", d.Tools)
	}
	if !reflect.DeepEqual(d.OS, []string{"linux", "darwin", "windows"}) {
		t.Errorf("OS = %v", d.OS)
	}
	if d.Arch != nil {
		t.Errorf("Arch = %v, want nil", d.Arch)
	}
	if d.Limit != 2048 {
		t.Errorf("Limit = %d", d.Limit)
	}
	if _, ok := d.StepByName("p1"); ok {
		t.Error("prerun must not be returned by StepByName")
	}
	if _, ok := d.StepByName("s2"); !ok {
		t.Error("StepByName")
	}
	s1, _ := d.StepByName("s1")
	if s1.Dir != filepath.Join(dir, "sub") || s1.Output != filepath.Join(dir, "out", "x.txt") {
		t.Errorf("s1 Dir = %q Output = %q", s1.Dir, s1.Output)
	}
	if s1.Description != "d" || !reflect.DeepEqual(s1.Args, []string{"$$x"}) || len(s1.Env) != 1 || s1.Env[0].Name != "K" {
		t.Errorf("s1 = %+v", s1)
	}
	s2, _ := d.StepByName("s2")
	if s2.Dir != dir || s2.Args == nil || s2.Sources == nil || s2.Env == nil || s2.Output != "" {
		t.Errorf("s2 defaults = %+v", s2)
	}
}

func TestLoadConfigOrder(t *testing.T) {
	cases := []struct {
		name   string
		files  map[string]string
		code   int
		detail string
	}{
		{"file format before step type", map[string]string{"fiisa.yml": configHead + "cache:\n  limit: 1G\nsteps:\n  - name: [a]\n    run: [sh]\n"}, CodeInvalidCacheLimit, "fiisa.yml:"},
		{"requirement duplicate before step name", map[string]string{"fiisa.yml": "version: 1\nrequirement:\n  tools: [sh, sh]\nsteps:\n  - name: A\n    run: [sh]\n"}, CodeDuplicateRequirementValue, "fiisa.yml:"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			dir := t.TempDir()
			configWrite(t, dir, testCase.files)
			_, e := LoadConfig(filepath.Join(dir, "fiisa.yml"))
			if e == nil || e.Code != testCase.code {
				t.Fatalf("got %v, want code %d", e, testCase.code)
			}
			if len(e.Detail) < len(testCase.detail) || e.Detail[:len(testCase.detail)] != testCase.detail {
				t.Errorf("detail %q, want prefix %q", e.Detail, testCase.detail)
			}
		})
	}
}

func configWrite(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		absolutePath := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(absolutePath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolutePath, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadConfigSubcommandSkipsStepVerify(t *testing.T) {
	tests := []struct {
		name string
		step string
	}{
		{"undeclared tool", "  - name: a\n    subcommand: x\n    run: [python]\n"},
		{"unknown field", "  - name: a\n    subcommand: x\n    model: m\n"},
		{"missing run", "  - name: a\n    subcommand: x\n"},
		{"absolute dir", "  - name: a\n    subcommand: x\n    dir: /x\n"},
		{"invalid argument reference", "  - name: a\n    subcommand: x\n    args: [$x]\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			configWrite(t, dir, map[string]string{"fiisa.yml": configHead + "steps:\n" + tt.step})
			if _, e := LoadConfig(filepath.Join(dir, "fiisa.yml")); e != nil {
				t.Fatalf("unexpected error: %v", e)
			}
		})
	}
}

func TestLoadConfigSubcommandCommonPart(t *testing.T) {
	tests := []struct {
		name  string
		steps string
		code  int
	}{
		{"missing name", "  - subcommand: x\n", CodeMissingRequiredField},
		{"name not scalar", "  - name: [a]\n    subcommand: x\n", CodeTypeMismatch},
		{"invalid step name", "  - name: A\n    subcommand: x\n", CodeInvalidStepName},
		{"duplicate step name", "  - name: a\n    subcommand: x\n  - name: a\n    run: [sh]\n", CodeDuplicateStepName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			configWrite(t, dir, map[string]string{"fiisa.yml": configHead + "steps:\n" + tt.steps})
			if _, e := LoadConfig(filepath.Join(dir, "fiisa.yml")); e == nil || e.Code != tt.code {
				t.Fatalf("got %v, want %d", e, tt.code)
			}
		})
	}
}
