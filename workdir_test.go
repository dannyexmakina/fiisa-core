package fiisa

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigKey(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"fiisa.yml", "bc836244-fb71-8778-a362-fe04b0bbbc4d"},
		{"", "e3b0c442-98fc-8c14-9afb-f4c8996fb924"},
	}
	for _, testCase := range tests {
		name, want := testCase.name, testCase.want
		if got := configKey(name); got != want {
			t.Errorf("configKey(%q) = %q, want %q", name, got, want)
		}
	}
	if configKey("a.yml") == configKey("b.yml") {
		t.Error("configKey: different names produced the same key")
	}
}

func TestWorkDirPaths(t *testing.T) {
	w := newTestWorkDir(t)
	root := filepath.Join(w.RootDir, ".fiisa", configKey("fiisa.yml"))
	tests := []struct{ got, want string }{
		{w.Root, root},
		{w.ConfigNameFile(), filepath.Join(root, "config")},
		{w.LockFile(), filepath.Join(root, "lock")},
		{w.LogsDir(), filepath.Join(root, "logs")},
		{w.FootprintDir("ff"), filepath.Join(root, "ff")},
		{w.PrerunDir("ns-setup"), filepath.Join(root, "4b9aa4b3-ccb3-848b-9ca1-8280df3bf03c")},
		{PrerunID("ns-setup"), "4b9aa4b3-ccb3-848b-9ca1-8280df3bf03c"},
	}
	for i, testCase := range tests {
		if testCase.got != testCase.want {
			t.Errorf("case %d: got %q, want %q", i, testCase.got, testCase.want)
		}
	}
}

func TestCacheRoot(t *testing.T) {
	d := &Config{RootDir: t.TempDir(), RootName: "fiisa.yml"}
	current := t.TempDir()
	t.Chdir(current)
	outside := filepath.Join(t.TempDir(), "c")
	tests := []struct{ dir, want string }{
		{"", filepath.Join(d.RootDir, ".fiisa")},
		{"c", filepath.Join(current, "c", ".fiisa")},
		{filepath.Join("a", "..", "c"), filepath.Join(current, "c", ".fiisa")},
		{outside, filepath.Join(outside, ".fiisa")},
	}
	for _, testCase := range tests {
		got, e := CacheRoot(d, testCase.dir)
		if e != nil || got != testCase.want {
			t.Errorf("%q: got %q %v, want %q", testCase.dir, got, e, testCase.want)
		}
	}
	got, _ := CacheRoot(d, "c")
	if w := NewWorkDir(d, got); w.Root != filepath.Join(current, "c", ".fiisa", configKey("fiisa.yml")) {
		t.Errorf("Root = %q", w.Root)
	}
}

func TestWorkDirDisplay(t *testing.T) {
	w := newTestWorkDir(t)
	outside := filepath.Join(filepath.Dir(w.RootDir), "other", "file")
	tests := []struct{ absolutePath, want string }{
		{filepath.Join(w.RootDir, "a", "b.txt"), "a/b.txt"},
		{w.RootDir, "."},
		{outside, outside},
		{filepath.Dir(w.RootDir), filepath.Dir(w.RootDir)},
	}
	for _, testCase := range tests {
		if got := w.Display(testCase.absolutePath); got != testCase.want {
			t.Errorf("display(%q) = %q, want %q", testCase.absolutePath, got, testCase.want)
		}
	}
}

func TestWorkDirPrepare(t *testing.T) {
	w := newTestWorkDir(t)
	lock, e := w.Prepare()
	if e != nil {
		t.Fatalf("prepare: %v", e)
	}
	b, err := os.ReadFile(w.ConfigNameFile())
	if err != nil || string(b) != "fiisa.yml" {
		t.Errorf("config = %q, %v", b, err)
	}
	_, e2 := w.Prepare()
	if e2 == nil || e2.Code != CodeLockAcquisitionFailed || !HasMessage(e2, MessageLockAcquisitionFailed) {
		t.Errorf("second prepare = %v, want exit code %d", e2, CodeLockAcquisitionFailed)
	}
	lock.Release()
	if err := os.WriteFile(w.ConfigNameFile(), []byte("old"), 0o666); err != nil {
		t.Fatal(err)
	}
	lock, e = w.Prepare()
	if e != nil {
		t.Fatalf("prepare after release: %v", e)
	}
	defer lock.Release()
	b, _ = os.ReadFile(w.ConfigNameFile())
	if string(b) != "fiisa.yml" {
		t.Errorf("config = %q, want fiisa.yml", b)
	}
}

func TestWorkDirPrepareCreateFailed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".fiisa"), nil, 0o666); err != nil {
		t.Fatal(err)
	}
	w := NewWorkDir(&Config{RootDir: dir, RootName: "fiisa.yml"}, filepath.Join(dir, ".fiisa"))
	_, e := w.Prepare()
	if e == nil || e.Code != CodeFiisaDirCreateFailed || !HasMessage(e, MessageFiisaDirCreateFailed) {
		t.Fatalf("prepare = %v, want exit code %d", e, CodeFiisaDirCreateFailed)
	}
	if !strings.HasPrefix(e.Detail, ".fiisa/"+configKey("fiisa.yml")+": ") {
		t.Errorf("Detail = %q", e.Detail)
	}
}

func TestRandomSuffix(t *testing.T) {
	for _, n := range []int{1, 5, 12} {
		s := RandomSuffix(n)
		if len(s) != n {
			t.Errorf("randomSuffix(%d) = %q, length %d", n, s, len(s))
		}
		for _, c := range s {
			if c < '0' || c > '9' {
				t.Errorf("randomSuffix(%d) = %q contains non-digit", n, s)
			}
		}
	}
}

func TestCreateTemp(t *testing.T) {
	dir := t.TempDir()
	f, err := createTemp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if filepath.Dir(f.Name()) != dir || !strings.HasPrefix(filepath.Base(f.Name()), TempPrefix) {
		t.Errorf("createTemp name = %q", f.Name())
	}
	if len(filepath.Base(f.Name())) != len(TempPrefix)+12 {
		t.Errorf("createTemp name = %q, want 12 digit suffix", f.Name())
	}
}

func TestWriteAtomic(t *testing.T) {
	writeErr := errors.New("write failed")
	tests := []struct {
		name    string
		data    string
		err     error
		wantErr bool
	}{
		{"success", "hello", nil, false},
		{"write error", "partial", writeErr, true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "sub", "dir")
			target := filepath.Join(dir, "out.txt")
			err := testWorkDirFor(t).WriteAtomic(target, func(w io.Writer) error {
				io.WriteString(w, testCase.data)
				return testCase.err
			})
			if (err != nil) != testCase.wantErr {
				t.Fatalf("writeAtomic err = %v", err)
			}
			names := listDir(t, dir)
			if testCase.wantErr {
				if len(names) != 0 {
					t.Errorf("files left after failure: %v", names)
				}
				return
			}
			if len(names) != 1 || names[0] != "out.txt" {
				t.Errorf("files = %v", names)
			}
			b, _ := os.ReadFile(target)
			if string(b) != testCase.data {
				t.Errorf("content = %q", b)
			}
		})
	}
}

func TestWriteAtomicOverwrite(t *testing.T) {
	target := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(target, []byte("old"), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := testWorkDirFor(t).WriteAtomic(target, func(w io.Writer) error { _, err := io.WriteString(w, "new"); return err }); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "new" {
		t.Errorf("content = %q", b)
	}
}

func TestFileSizeDirSize(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o777); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "x"), make([]byte, 10), 0o666)
	os.WriteFile(filepath.Join(dir, "a", "y"), make([]byte, 20), 0o666)
	os.WriteFile(filepath.Join(dir, "a", "b", "z"), make([]byte, 30), 0o666)
	tests := []struct {
		path string
		want int64
	}{
		{filepath.Join(dir, "x"), 10},
		{filepath.Join(dir, "missing"), 0},
		{filepath.Join(dir, "a"), 0},
	}
	for _, testCase := range tests {
		if got := FileSize(testCase.path); got != testCase.want {
			t.Errorf("fileSize(%q) = %d, want %d", testCase.path, got, testCase.want)
		}
	}
	if got := DirSize(dir); got != 60 {
		t.Errorf("dirSize = %d, want 60", got)
	}
	if got := DirSize(filepath.Join(dir, "missing")); got != 0 {
		t.Errorf("dirSize(missing) = %d, want 0", got)
	}
}

func newTestWorkDir(t *testing.T) *WorkDir {
	t.Helper()
	dir := t.TempDir()
	return NewWorkDir(&Config{RootDir: dir, RootName: "fiisa.yml"}, filepath.Join(dir, ".fiisa"))
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func testWorkDirFor(t *testing.T) *WorkDir {
	t.Helper()
	dir := t.TempDir()
	return NewWorkDir(&Config{RootDir: dir, RootName: "fiisa.yml"}, filepath.Join(dir, ".fiisa"))
}
