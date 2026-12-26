package core

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dannyexmakina/fiisa-core"
	"github.com/google/uuid"
)

const cacheTestYAML = `version: 1
requirement:
  tools: [sh]
prerun:
  - name: p
    run: [sh]
steps:
  - name: ns-b
    run: [sh]
  - name: a
    run: [sh]
  - name: c
    run: [sh]
`

func TestCacheStatus(t *testing.T) {
	file := writeConfigName(t)
	var out, errorBuffer bytes.Buffer
	terminal := fiisa.NewTerminal(&out, &errorBuffer)
	if e := CacheStatus(file, "", terminal); e != nil {
		t.Fatalf("%v", e)
	}
}

func TestCacheStatusConfigNotFound(t *testing.T) {
	file := filepath.Join(t.TempDir(), "none.yml")
	var out, errorBuffer bytes.Buffer
	terminal := fiisa.NewTerminal(&out, &errorBuffer)
	if e := CacheStatus(file, "", terminal); e == nil || e.Code != fiisa.CodeConfigFileNotFound {
		t.Fatalf("got %v", e)
	}
}

func TestCacheStatusTable(t *testing.T) {
	d := cacheTestConfig(t, cacheTestYAML)
	key := filepath.Base(fiisa.NewWorkDir(d, filepath.Join(d.RootDir, ".fiisa")).Root)
	a, b := cacheTestFootprint(t, d, "a"), cacheTestFootprint(t, d, "ns-b")
	tests := []struct {
		name  string
		dir   string
		setup func(w *fiisa.WorkDir)
		want  []string
	}{
		{"no cache dir", "", func(w *fiisa.WorkDir) {}, []string{
			"config: fiisa.yml",
			"dir: .fiisa/" + key,
			"total: 0.0 B / limit: none",
		}},
		{"folders", "", func(w *fiisa.WorkDir) {
			cacheTestFolder(t, w, a, "12345")
			cacheTestFolder(t, w, b, "1")
			cacheTestFolder(t, w, cacheTestHash("unused"), "123")
			os.WriteFile(w.ConfigNameFile(), []byte("other.yml"), 0o666)
			d.Limit = 10 << 30
		}, []string{
			"config: other.yml",
			"dir: .fiisa/" + key,
			"- ns-b: " + b + " 2.0 B",
			"- a: " + a + " 6.0 B",
			"total: 21.0 B / limit: 10.0 GB",
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			d.Limit = 0
			w := fiisa.NewWorkDir(d, filepath.Join(d.RootDir, ".fiisa"))
			os.RemoveAll(filepath.Join(d.RootDir, ".fiisa"))
			testCase.setup(w)
			terminal, out := cacheCommandTerminal()
			if ee := printStatus(d, w, terminal); ee != nil {
				t.Fatal(ee)
			}
			if got := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n"); strings.Join(got, "\n") != strings.Join(testCase.want, "\n") {
				t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(testCase.want, "\n"))
			}
		})
	}
}

func TestCacheStatusDirOutsideRoot(t *testing.T) {
	d := cacheTestConfig(t, cacheTestYAML)
	outside := filepath.Join(t.TempDir(), ".fiisa")
	w := fiisa.NewWorkDir(d, outside)
	terminal, out := cacheCommandTerminal()
	if ee := printStatus(d, w, terminal); ee != nil {
		t.Fatal(ee)
	}
	if want := "dir: " + w.Root + "\n"; !strings.Contains(out.String(), want) {
		t.Fatalf("output %q does not contain %q", out.String(), want)
	}
}

func cacheCommandTerminal() (*fiisa.Terminal, *bytes.Buffer) {
	var out, errorOutput bytes.Buffer
	return fiisa.NewTerminal(&out, &errorOutput), &out
}

func cacheTestHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	var u uuid.UUID
	copy(u[:], sum[:])
	u[6] = (u[6] & 0x0f) | 0x80
	u[8] = (u[8] & 0x3f) | 0x80
	return u.String()
}

func cacheTestConfig(t *testing.T, body string) *fiisa.Config {
	t.Helper()
	file := filepath.Join(t.TempDir(), "fiisa.yml")
	if err := os.WriteFile(file, []byte(body), 0o666); err != nil {
		t.Fatal(err)
	}
	d, e := fiisa.LoadConfig(file)
	if e != nil {
		t.Fatal(e)
	}
	return d
}

func cacheTestFootprint(t *testing.T, d *fiisa.Config, name string) string {
	t.Helper()
	s, ok := d.StepByName(name)
	if !ok {
		t.Fatalf("step %s not found", name)
	}
	return fiisa.StepFootprint(d.RootDir, s)
}

func cacheTestFolder(t *testing.T, w *fiisa.WorkDir, name, stdout string) string {
	t.Helper()
	dir := filepath.Join(w.Root, name)
	if err := os.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	for file, content := range map[string]string{"stdout": stdout, "stderr": "", "code": "0"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func cacheTestNever() bool { return false }
