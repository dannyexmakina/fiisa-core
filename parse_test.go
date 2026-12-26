package fiisa

import (
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestParseYAML(t *testing.T) {
	cases := []struct {
		name string
		data string
		code int
		line int
	}{
		{"valid", "version: 1\nsteps:\n  - name: a\n    run: [sh]\n", 0, 0},
		{"leading document start", "---\nversion: 1\n", 0, 0},
		{"quoted null", "version: \"null\"\ncache: \"\"\n", 0, 0},
		{"empty file", "", 0, 0},
		{"bom", "\xEF\xBB\xBFversion: 1\n", CodeByteOrderMarkNotAllowed, 1},
		{"invalid utf8", "version: 1\ncache: \xff\n", CodeInvalidUTF8, 2},
		{"syntax error", "version: [b\n", CodeYAMLSyntaxError, 0},
		{"second document", "version: 1\n---\nc: d\n", CodeMultipleDocumentsNotAllowed, 2},
		{"document end", "version: 1\n...\n", CodeMultipleDocumentsNotAllowed, 2},
		{"anchor", "version: &x b\n", CodeAnchorNotAllowed, 1},
		{"alias", "version: &x b\ncache: *x\n", CodeAnchorNotAllowed, 1},
		{"merge key", "version: 1\ncache:\n  <<: e\n", CodeAnchorNotAllowed, 3},
		{"tag", "version: !!str b\n", CodeTagNotAllowed, 1},
		{"literal block", "version: |\n  b\n", CodeMultiLineStringNotAllowed, 1},
		{"folded block", "version: >\n  b\n", CodeMultiLineStringNotAllowed, 1},
		{"flow mapping", "cache: {limit: c}\n", CodeFlowMappingNotAllowed, 1},
		{"duplicate key", "version: 1\ncache: d\nversion: e\n", CodeDuplicateKey, 3},
		{"non scalar key", "[a]: b\n", CodeNonScalarKey, 1},
		{"empty value", "version:\n", CodeEmptyValueNotAllowed, 1},
		{"tilde", "version: ~\n", CodeEmptyValueNotAllowed, 1},
		{"null", "version: null\n", CodeEmptyValueNotAllowed, 1},
		{"empty array", "steps: []\n", CodeEmptyValueNotAllowed, 1},
		{"step field", "steps:\n  - name: a\n    env:\n      X: !!str b\n", CodeTagNotAllowed, 4},
		{"first by position", "version: |\n  x\ncache: !!str c\n", CodeMultiLineStringNotAllowed, 1},
		{"first by position reversed", "cache: !!str c\nversion: |\n  x\n", CodeTagNotAllowed, 1},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			f := &sourceFile{absolutePath: "/x/fiisa.yml", display: "fiisa.yml", data: []byte(testCase.data)}
			e := f.parseYAML()
			if testCase.code == 0 {
				if e != nil {
					t.Fatalf("unexpected error: %v", e)
				}
				return
			}
			if e == nil {
				t.Fatalf("expected code %d, got nil", testCase.code)
			}
			if e.Code != testCase.code {
				t.Fatalf("code = %d, want %d (%v)", e.Code, testCase.code, e)
			}
			if testCase.line > 0 {
				want := "fiisa.yml:" + strconv.Itoa(testCase.line) + ":"
				if !strings.HasPrefix(e.Detail, want) {
					t.Errorf("detail = %q, want prefix %q", e.Detail, want)
				}
			}
		})
	}
}

func TestDuplicateKeyDetail(t *testing.T) {
	f := &sourceFile{display: "fiisa.yml", data: []byte("version: 1\nversion: 1\n")}
	e := f.parseYAML()
	if e == nil || e.Code != CodeDuplicateKey {
		t.Fatalf("got %v", e)
	}
	if want := DetailConfig("fiisa.yml", 2, `duplicate key "version" (first defined at fiisa.yml:1)`); e.Detail != want {
		t.Errorf("detail = %q, want %q", e.Detail, want)
	}
}

func TestInvalidUTF8Line(t *testing.T) {
	cases := []struct {
		data string
		want int
	}{
		{"\xff", 1},
		{"a\nb\n\xfe", 3},
		{"a\nb", 2},
	}
	for _, testCase := range cases {
		if got := invalidUTF8Line([]byte(testCase.data)); got != testCase.want {
			t.Errorf("invalidUTF8Line(%q) = %d, want %d", testCase.data, got, testCase.want)
		}
	}
}

func TestDocumentEndLine(t *testing.T) {
	cases := []struct {
		data string
		want int
	}{
		{"a: b\n", 0},
		{"a: b\n...\n", 2},
		{"a: b\r\n...\r\n", 2},
		{"a: b\n... # c\n", 2},
		{"a: b\n....\n", 0},
		{"a: \"...\"\n", 0},
	}
	for _, testCase := range cases {
		if got := documentEndLine([]byte(testCase.data)); got != testCase.want {
			t.Errorf("documentEndLine(%q) = %d, want %d", testCase.data, got, testCase.want)
		}
	}
}

func TestIsNullScalar(t *testing.T) {
	for _, v := range []string{"", "~", "null", "Null", "NULL"} {
		if !isNullScalar(v) {
			t.Errorf("isNullScalar(%q) = false", v)
		}
	}
	for _, v := range []string{"nil", "NuLL", "a"} {
		if isNullScalar(v) {
			t.Errorf("isNullScalar(%q) = true", v)
		}
	}
}

func TestNameAndPathHelpers(t *testing.T) {
	for _, s := range []string{"a", "0a", "a-b_c"} {
		if !ValidStepName(s) {
			t.Errorf("ValidStepName(%q) = false", s)
		}
	}
	for _, s := range []string{"", "-a", "A", "a__b", "a:b"} {
		if ValidStepName(s) {
			t.Errorf("ValidStepName(%q) = true", s)
		}
	}
	root := filepath.Join(string(filepath.Separator), "r")
	cases := []struct {
		absolutePath string
		want         bool
	}{
		{root, false},
		{filepath.Join(root, "a"), false},
		{filepath.Join(root, "..a"), false},
		{filepath.Dir(root), true},
		{filepath.Join(root, "..", "x"), true},
	}
	for _, testCase := range cases {
		if got := outsideRoot(root, testCase.absolutePath); got != testCase.want {
			t.Errorf("outsideRoot(%q) = %v, want %v", testCase.absolutePath, got, testCase.want)
		}
	}
	if got := sameVariableName("A", "a"); got != (runtime.GOOS == "windows") {
		t.Errorf("sameVarName(A, a) = %v", got)
	}
	if got := hasPathSeparator(`a\b`); got != (runtime.GOOS == "windows") {
		t.Errorf(`hasPathSeparator(a\b) = %v`, got)
	}
	if !hasPathSeparator("a/b") || hasPathSeparator("ab") {
		t.Error("hasPathSeparator")
	}
	if !strings.HasPrefix(configNames()[0], "fiisa."+runtime.GOOS) {
		t.Error("configNames")
	}
}

func TestFindConfig(t *testing.T) {
	root := t.TempDir()
	configWrite(t, root, map[string]string{
		"fiisa.yml":                               "a",
		"sub/fiisa." + runtime.GOOS + ".yml":      "b",
		"sub/goos/fiisa." + runtime.GOOS + ".yml": "c",
		"sub/goos/fiisa.yml":                      "e",
		"sub/deep/.keep":                          "",
		"sub/fiisa.yaml":                          "d",
		"dironly/fiisa.yml/.keep":                 "",
	})
	cases := []struct {
		name, currentDir, file string
		code                   int
		want                   string
	}{
		{"default in parent", "sub/deep", "", 0, "b"},
		{"goos in cwd", "sub", "", 0, "b"},
		{"goos before plain", "sub/goos", "", 0, "c"},
		{"plain in root", ".", "", 0, "a"},
		{"file relative", "sub", "fiisa.yaml", 0, "d"},
		{"file not found", ".", "missing.yml", CodeConfigFileNotFound, ""},
		{"file is directory", ".", "sub", CodeConfigFileNotFound, ""},
		{"directory skipped", "dironly", "", 0, "a"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Chdir(filepath.Join(root, filepath.FromSlash(testCase.currentDir)))
			p, data, e := findConfig(testCase.file)
			if testCase.code != 0 {
				if e == nil || e.Code != testCase.code {
					t.Fatalf("got %v, want code %d", e, testCase.code)
				}
				return
			}
			if e != nil {
				t.Fatalf("unexpected error: %v", e)
			}
			if string(data) != testCase.want || !filepath.IsAbs(p) {
				t.Errorf("path %q data %q, want %q", p, data, testCase.want)
			}
		})
	}
}

func TestParseSize(t *testing.T) {
	cases := []struct {
		inputs string
		want   int64
		ok     bool
	}{
		{"1B", 1, true},
		{"10KB", 10 << 10, true},
		{"3MB", 3 << 20, true},
		{"10GB", 10 << 30, true},
		{"2TB", 2 << 40, true},
		{"0B", 0, false},
		{"01B", 0, false},
		{"1kb", 0, false},
		{"1 GB", 0, false},
		{"8388608TB", 0, false},
		{"8388607TB", 8388607 << 40, true},
	}
	for _, testCase := range cases {
		got, ok := ParseSize(testCase.inputs)
		if got != testCase.want || ok != testCase.ok {
			t.Errorf("ParseSize(%q) = %d %v, want %d %v", testCase.inputs, got, ok, testCase.want, testCase.ok)
		}
	}
}
