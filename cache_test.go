package fiisa

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFormatSize(t *testing.T) {
	tests := []struct {
		n    int64
		want string
	}{
		{0, "0.0 B"},
		{512, "512.0 B"},
		{1023, "1023.0 B"},
		{1024, "1.0 KB"},
		{1048575, "1.0 MB"},
		{10 << 30, "10.0 GB"},
		{2048 << 40, "2048.0 TB"},
	}
	for _, testCase := range tests {
		if got := FormatSize(testCase.n); got != testCase.want {
			t.Errorf("formatSize(%d) = %q, want %q", testCase.n, got, testCase.want)
		}
	}
}

func TestIsSkippable(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"all files and code 0", map[string]string{"stdout": "o", "stderr": "", "code": "0"}, true},
		{"no folder", nil, false},
		{"code not 0", map[string]string{"stdout": "o", "stderr": "", "code": "1"}, false},
		{"code with newline", map[string]string{"stdout": "o", "stderr": "", "code": "0\n"}, false},
		{"empty code", map[string]string{"stdout": "o", "stderr": "", "code": ""}, false},
		{"no code", map[string]string{"stdout": "o", "stderr": ""}, false},
		{"no stdout", map[string]string{"stderr": "", "code": "0"}, false},
		{"no stderr", map[string]string{"stdout": "o", "code": "0"}, false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			w := NewWorkDir(&Config{RootDir: root, RootName: "fiisa.yml"}, filepath.Join(root, ".fiisa"))
			dir := w.FootprintDir(hashBytes([]byte("a")))
			if testCase.files != nil {
				if err := os.MkdirAll(dir, 0o777); err != nil {
					t.Fatal(err)
				}
			}
			for name, content := range testCase.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o666); err != nil {
					t.Fatal(err)
				}
			}
			got, e := w.isSkippable(dir)
			if e != nil || got != testCase.want {
				t.Errorf("isSkippable = %v, %v, want %v", got, e, testCase.want)
			}
		})
	}
}

func TestIsSkippableReadFailed(t *testing.T) {
	root := t.TempDir()
	w := NewWorkDir(&Config{RootDir: root, RootName: "fiisa.yml"}, filepath.Join(root, ".fiisa"))
	dir := w.FootprintDir(hashBytes([]byte("a")))
	if err := os.MkdirAll(filepath.Join(dir, CodeFileName), 0o777); err != nil {
		t.Fatal(err)
	}
	got, e := w.isSkippable(dir)
	if got || e == nil || e.Code != CodeCacheReadFailed || !HasMessage(e, MessageCacheReadFailed) {
		t.Fatalf("got %v, %v", got, e)
	}
	if want := []string{"Check the permissions of " + w.Display(filepath.Join(dir, CodeFileName)) + "."}; len(e.Hint) != 1 || e.Hint[0] != want[0] {
		t.Errorf("hint = %q, want %q", e.Hint, want)
	}
}
