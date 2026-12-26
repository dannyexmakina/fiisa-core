package fiisa

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestStepConfigValue(t *testing.T) {
	root := t.TempDir()
	s := footprintTestStep(root)
	got := string(footprintBytes(stepConfigValue(root, s)))
	want := "\x88" +
		"\x69ns-render" +
		"\x82\x75sub/scripts/render.sh\x69--verbose" +
		"\x82\x67--input\x67$stdout" +
		"\x81\x77sub/templates/**/*.tmpl" +
		"\x61." +
		"\x6erender-log.txt" +
		"\x61x" +
		"\xa0"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if s.Run[0] != "scripts/render.sh" {
		t.Errorf("stepConfigValue modified s.Run: %v", s.Run)
	}

	s2 := &Step{Name: "a", Run: []string{"go", "build"}, Dir: root, file: &configFile{dir: root}}
	got = string(footprintBytes(stepConfigValue(root, s2)))
	want = "\x88\x61a\x82\x62go\x65build\x80\x80\x61.\x60\x60\xa0"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestFootprintIgnoresDescription(t *testing.T) {
	root := t.TempDir()
	a, b := footprintTestStep(root), footprintTestStep(root)
	a.Description = "a"
	b.Description = "b"
	fa := StepFootprint(root, a)
	fb := StepFootprint(root, b)
	if fa != fb {
		t.Errorf("description changed the footprint: %s, %s", fa, fb)
	}
}

func TestFootprintSubcommandFields(t *testing.T) {
	footprint := func(step string) string {
		dir := t.TempDir()
		configWrite(t, dir, map[string]string{"fiisa.yml": "version: 1\nsteps:\n  - name: a\n    subcommand: x\n" + step})
		d, e := LoadConfig(filepath.Join(dir, "fiisa.yml"))
		if e != nil {
			t.Fatalf("LoadConfig: %v", e)
		}
		s, _ := d.StepByName("a")
		return StepFootprint(d.RootDir, s)
	}
	base := footprint("    model: m\n    options:\n      k: [1, 2]\n")
	tests := []struct {
		name string
		step string
		same bool
	}{
		{"same", "    model: m\n    options:\n      k: [1, 2]\n", true},
		{"description", "    description: d\n    model: m\n    options:\n      k: [1, 2]\n", true},
		{"key order", "    options:\n      k: [1, 2]\n    model: m\n", true},
		{"value", "    model: n\n    options:\n      k: [1, 2]\n", false},
		{"nested value", "    model: m\n    options:\n      k: [1, 3]\n", false},
		{"missing field", "    model: m\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := footprint(tt.step) == base; got != tt.same {
				t.Errorf("same footprint = %v, want %v", got, tt.same)
			}
		})
	}
}

func TestFootprintBytes(t *testing.T) {
	tests := []struct {
		inputs any
		want   string
	}{
		{map[string]string{}, "\xa0"},
		{map[string]string(nil), "\xa0"},
		{[]string(nil), "\x80"},
		{map[string]string{"bb": "2", "c": "3", "a": "1"}, "\xa3\x61a\x611\x61c\x613\x62bb\x612"},
		{strings.Repeat("a", 24), "\x78\x18" + strings.Repeat("a", 24)},
		{[3]string{"x", "y", "z"}, "\x83\x61x\x61y\x61z"},
	}
	for _, testCase := range tests {
		if got := string(footprintBytes(testCase.inputs)); got != testCase.want {
			t.Errorf("footprintBytes(%v) = %q, want %q", testCase.inputs, got, testCase.want)
		}
	}
}

func TestCleanProgramAbsolute(t *testing.T) {
	root := t.TempDir()
	absolutePath := filepath.ToSlash(filepath.Join(root, "x", "..", "bin", "tool"))
	s := &Step{Run: []string{absolutePath}, file: &configFile{dir: root}}
	want := filepath.ToSlash(filepath.Join(root, "bin", "tool"))
	if got := cleanProgram(root, s); got != want {
		t.Errorf("cleanProgram = %q, want %q", got, want)
	}
	if got := programPath(s); got != filepath.Join(root, "bin", "tool") {
		t.Errorf("programPath = %q", got)
	}
}

func TestStepFootprint(t *testing.T) {
	root := t.TempDir()
	s := footprintTestStep(root)
	s.Env = []envVariable{{Name: "K", Value: "v"}}
	elements := [2]string{
		hashBytes(footprintBytes(stepConfigValue(root, s))),
		hashBytes([]byte("\xa1\x61K\x61v")),
	}
	footprint := StepFootprint(root, s)
	if want := hashBytes([]byte("\x82\x78\x24" + strings.Join(elements[:], "\x78\x24"))); footprint != want {
		t.Errorf("footprint = %q, want %q", footprint, want)
	}

	empty := footprintTestStep(root)
	wantEmpty := hashBytes(footprintBytes([2]string{hashBytes(footprintBytes(stepConfigValue(root, empty))), hashBytes([]byte("\xa0"))}))
	if got := StepFootprint(root, empty); got != wantEmpty {
		t.Errorf("footprint without env = %q, want %q", got, wantEmpty)
	}

	s2 := footprintTestStep(root)
	s2.Env = s.Env
	s2.Subcommand = "y"
	if StepFootprint(root, s2) == footprint {
		t.Error("footprint did not change with subcommand")
	}
	s3 := footprintTestStep(root)
	s3.Env = s.Env
	s3.Overwrite = true
	if StepFootprint(root, s3) != footprint {
		t.Error("footprint changed with overwrite")
	}
	s4 := footprintTestStep(root)
	s4.Env = []envVariable{{Name: "K", Value: "w"}}
	if StepFootprint(root, s4) == footprint {
		t.Error("footprint did not change with env value")
	}
}

func TestMergedEnv(t *testing.T) {
	s := &Step{Env: []envVariable{{Name: "A", Value: "1"}, {Name: "B", Value: "2"}}}
	want := map[string]string{"A": "1", "B": "2"}
	if got := mergedEnv(s); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := mergedEnv(&Step{}); got == nil || len(got) != 0 {
		t.Errorf("no env: got %v, want empty map", got)
	}
}

func TestUsedOutputs(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"$stdout"}, "stdout"},
		{[]string{"$stderr", "$stdout", "$stderr"}, "stderr,stdout"},
		{[]string{"$$stdout", "x$stdout"}, ""},
	}
	for _, testCase := range tests {
		if got := strings.Join(usedOutputs(&Step{Args: testCase.args}), ","); got != testCase.want {
			t.Errorf("referencedOutputs(%v) = %q, want %q", testCase.args, got, testCase.want)
		}
	}
}

func TestRootRelative(t *testing.T) {
	root := t.TempDir()
	tests := []struct{ absolutePath, want string }{
		{root, "."},
		{filepath.Join(root, "a", "b"), "a/b"},
		{filepath.Join(root, "a", "..", "c"), "c"},
	}
	for _, testCase := range tests {
		if got := rootRelative(root, testCase.absolutePath); got != testCase.want {
			t.Errorf("rootRelative(%q) = %q, want %q", testCase.absolutePath, got, testCase.want)
		}
	}
}

func TestResolvePattern(t *testing.T) {
	root := t.TempDir()
	tests := []struct{ fileDir, pattern, want string }{
		{root, "src/**/*.go", "src/**/*.go"},
		{filepath.Join(root, "lib"), "../src/*.go", "src/*.go"},
		{filepath.Join(root, "lib"), "./a/b", "lib/a/b"},
	}
	for _, testCase := range tests {
		if got := resolvePattern(root, testCase.fileDir, testCase.pattern); got != testCase.want {
			t.Errorf("resolvePattern(%q, %q) = %q, want %q", testCase.fileDir, testCase.pattern, got, testCase.want)
		}
	}
}

func TestGlobMatch(t *testing.T) {
	root := t.TempDir()
	writeFilesFootprint(t, root,
		"a.go", "b.txt", ".hidden.go", "A.GO",
		"src/x.go", "src/y.txt", "src/deep/z.go", "src/deep/more/w.go",
		"src/{b}.go", "dir.go/inner.txt",
		".fiisa/k/cache.go", ".fiisa/excluded.go", "cache/kept.go", "sub/.fiisa/excluded.go", "sub/file/.fiisa",
	)
	tests := []struct {
		pattern string
		want    string
	}{
		{"*.go", ".hidden.go,a.go"},
		{"a.go", "a.go"},
		{"A.go", ""},
		{"src/*.go", "src/x.go,src/{b}.go"},
		{"src/**/*.go", "src/deep/more/w.go,src/deep/z.go,src/x.go,src/{b}.go"},
		{"**/*.go", ".hidden.go,a.go,cache/kept.go,src/deep/more/w.go,src/deep/z.go,src/x.go,src/{b}.go"},
		{"**/.fiisa", "sub/file/.fiisa"},
		{"sub/.fiisa/*.go", ""},
		{"src/**", "src/deep/more/w.go,src/deep/z.go,src/x.go,src/y.txt,src/{b}.go"},
		{"src/deep/**/w.go", "src/deep/more/w.go"},
		{"src/?.go", "src/x.go"},
		{"src/[xy].*", "src/x.go,src/y.txt"},
		{"src/[^x].*", "src/y.txt"},
		{"src/a**.go", ""},
		{"src/x**.go", "src/x.go"},
		{"src", ""},
		{"dir.go", ""},
		{"missing/*.go", ""},
		{".fiisa/k/cache.go", ""},
		{".fiisa/*.go", ""},
		{".", ""},
	}
	for _, testCase := range tests {
		got, err := globMatch(root, testCase.pattern)
		if err != nil {
			t.Errorf("globMatch(%q) err = %v", testCase.pattern, err)
			continue
		}
		if s := strings.Join(got, ","); s != testCase.want {
			t.Errorf("globMatch(%q) = %q, want %q", testCase.pattern, s, testCase.want)
		}
	}
}

func TestGlobMatchSymLink(t *testing.T) {
	root := t.TempDir()
	writeFilesFootprint(t, root, "real/f.txt")
	links := []struct{ target, name string }{
		{filepath.Join(root, "real", "f.txt"), "link.txt"},
		{filepath.Join(root, "real"), "linkdir"},
		{filepath.Join(root, "nothing"), "broken.txt"},
	}
	for _, l := range links {
		if err := os.Symlink(l.target, filepath.Join(root, l.name)); err != nil {
			t.Skipf("symlink not available: %v", err)
		}
	}
	tests := []struct{ pattern, want string }{
		{"*.txt", "link.txt"},
		{"**", "link.txt,real/f.txt"},
		{"linkdir/*", ""},
		{"linkdir", ""},
	}
	for _, testCase := range tests {
		got, err := globMatch(root, testCase.pattern)
		if err != nil {
			t.Errorf("globMatch(%q) err = %v", testCase.pattern, err)
			continue
		}
		if s := strings.Join(got, ","); s != testCase.want {
			t.Errorf("globMatch(%q) = %q, want %q", testCase.pattern, s, testCase.want)
		}
	}
}

func TestGlobMatchReadError(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("permission test requires non-root Unix")
	}
	root := t.TempDir()
	writeFilesFootprint(t, root, "locked/a.go")
	locked := filepath.Join(root, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o777)
	_, err := globMatch(root, "**/*.go")
	var readError *ReadError
	if !errors.As(err, &readError) || readError.Path != locked {
		t.Errorf("globMatch err = %v, want *readError for %q", err, locked)
	}
}

func TestMatchPatterns(t *testing.T) {
	root := t.TempDir()
	writeFilesFootprint(t, root, "lib/a.go", "lib/b.go", "lib/c.txt")
	s := &Step{file: &configFile{dir: filepath.Join(root, "lib")}}
	paths, empty, err := matchPatterns(root, s, []string{"*.txt", "*.go", "a.go", "none/*", "x.md"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(paths, ","); got != "lib/a.go,lib/b.go,lib/c.txt" {
		t.Errorf("paths = %q", got)
	}
	if got := strings.Join(empty, ","); got != "none/*,x.md" {
		t.Errorf("empty = %q", got)
	}
}

func TestHashFunctions(t *testing.T) {
	root := t.TempDir()
	writeFilesFootprint(t, root, "a/b.txt")
	want := "5550000d-3b1c-81ff-9d8a-d3380f759f84"
	if got := hashBytes([]byte("a/b.txt")); got != want {
		t.Errorf("hashBytes = %q", got)
	}
	var err error = &ReadError{Path: filepath.Join(root, "missing"), Err: os.ErrNotExist}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ReadError does not unwrap: %v", err)
	}
	if !strings.HasPrefix(err.Error(), filepath.Join(root, "missing")+": ") {
		t.Errorf("readError string = %q", err.Error())
	}
}

func footprintTestStep(root string) *Step {
	return &Step{
		Name:       "ns-render",
		Run:        []string{"scripts/render.sh", "--verbose"},
		Args:       []string{"--input", "$stdout"},
		Sources:    []string{"templates/**/*.tmpl"},
		Dir:        root,
		Output:     filepath.Join(root, "render-log.txt"),
		Subcommand: "x",
		file:       &configFile{dir: filepath.Join(root, "sub")},
	}
}

func writeFilesFootprint(t *testing.T, root string, files ...string) {
	t.Helper()
	for _, f := range files {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f), 0o666); err != nil {
			t.Fatal(err)
		}
	}
}
