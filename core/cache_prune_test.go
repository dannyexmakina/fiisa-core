package core

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dannyexmakina/fiisa-core"
)

func TestCachePrune(t *testing.T) {
	file := writeConfigName(t)
	var out, errorBuffer bytes.Buffer
	terminal := fiisa.NewTerminal(&out, &errorBuffer)
	if e := CachePrune(file, "", nil, false, terminal, func() bool { return false }); e != nil {
		t.Fatalf("%v", e)
	}
}

func TestCachePruneConfigNotFound(t *testing.T) {
	file := filepath.Join(t.TempDir(), "none.yml")
	var out, errorBuffer bytes.Buffer
	terminal := fiisa.NewTerminal(&out, &errorBuffer)
	if e := CachePrune(file, "", nil, false, terminal, func() bool { return false }); e == nil || e.Code != fiisa.CodeConfigFileNotFound {
		t.Fatalf("got %v", e)
	}
}

func TestCachePruneConditions(t *testing.T) {
	d := cacheTestConfig(t, cacheTestYAML)
	a, b := cacheTestFootprint(t, d, "a"), cacheTestFootprint(t, d, "ns-b")
	prerun := fiisa.PrerunID("p")
	unused := cacheTestHash("unused")
	tests := []struct {
		name    string
		steps   []string
		all     bool
		removed []string
		lines   []string
		size    string
		temp    bool
		logs    bool
		other   bool
	}{
		{"no condition", nil, false, []string{unused}, []string{"- deleted: " + unused + " 5.0 B"}, "6.0 B", true, false, false},
		{"step", []string{"a", "missing", "p"}, false, []string{a}, []string{"- a: " + a + " 6.0 B"}, "6.0 B", false, false, false},
		{"all", nil, true, []string{a, b, prerun, unused}, []string{
			"- p: " + prerun + " 3.0 B",
			"- ns-b: " + b + " 2.0 B",
			"- a: " + a + " 6.0 B",
			"- deleted: " + unused + " 5.0 B",
		}, "18.0 B", true, true, true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			w := fiisa.NewWorkDir(d, filepath.Join(t.TempDir(), ".fiisa"))
			folders := map[string]string{a: "12345", b: "1", prerun: "12", unused: "1234"}
			for name, stdout := range folders {
				cacheTestFolder(t, w, name, stdout)
			}
			logs := filepath.Join(w.LogsDir(), "run", "events.jsonl")
			os.MkdirAll(filepath.Dir(logs), 0o777)
			os.WriteFile(logs, []byte("x"), 0o666)
			other := filepath.Join(w.Root, "other")
			os.MkdirAll(other, 0o777)
			temp := filepath.Join(w.Root, fiisa.TempPrefix+"1")
			os.WriteFile(temp, []byte("x"), 0o666)
			terminal, out := cacheCommandTerminal()
			if ee := pruneCache(d, w, testCase.steps, testCase.all, terminal, cacheTestNever); ee != nil {
				t.Fatalf("prune: %v", ee)
			}
			header := []string{"config: fiisa.yml", "dir: " + w.Display(w.Root)}
			want := strings.Join(append(append(header, testCase.lines...), "total: "+testCase.size), "\n") + "\n"
			if out.String() != want {
				t.Fatalf("output\n%s\nwant\n%s", out.String(), want)
			}
			for name := range folders {
				_, err := os.Stat(filepath.Join(w.Root, name))
				if gone := os.IsNotExist(err); gone != fiisa.ContainsString(testCase.removed, name) {
					t.Errorf("folder %s removed = %v", name, gone)
				}
			}
			for _, check := range []struct {
				path string
				gone bool
			}{{temp, testCase.temp}, {logs, testCase.logs}, {other, testCase.other}} {
				_, err := os.Stat(check.path)
				if gone := os.IsNotExist(err); gone != check.gone {
					t.Errorf("%s removed = %v, want %v", check.path, gone, check.gone)
				}
			}
			for _, keep := range []string{w.LockFile(), w.ConfigNameFile()} {
				if _, err := os.Stat(keep); err != nil {
					t.Errorf("%s: %v", keep, err)
				}
			}
		})
	}
}

func TestCachePruneInterrupted(t *testing.T) {
	d := cacheTestConfig(t, cacheTestYAML)
	w := fiisa.NewWorkDir(d, filepath.Join(t.TempDir(), ".fiisa"))
	dir := cacheTestFolder(t, w, cacheTestHash("unused"), "1")
	terminal, _ := cacheCommandTerminal()
	if ee := pruneCache(d, w, nil, false, terminal, func() bool { return true }); ee == nil || ee.Code != fiisa.CodeInterrupted {
		t.Fatalf("got %v", ee)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("folder removed: %v", err)
	}
}

func TestCachePruneFailures(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root は権限を無視する")
	}
	d := cacheTestConfig(t, cacheTestYAML)
	t.Run("read failed", func(t *testing.T) {
		w := fiisa.NewWorkDir(d, filepath.Join(t.TempDir(), ".fiisa"))
		lock, e := w.Prepare()
		if e != nil {
			t.Fatal(e)
		}
		lock.Release()
		os.Chmod(w.Root, 0o300)
		t.Cleanup(func() { os.Chmod(w.Root, 0o777) })
		terminal, _ := cacheCommandTerminal()
		if ee := pruneCache(d, w, nil, false, terminal, cacheTestNever); ee == nil || ee.Code != fiisa.CodeCacheReadFailed {
			t.Fatalf("got %v", ee)
		}
	})
	t.Run("remove failed", func(t *testing.T) {
		w := fiisa.NewWorkDir(d, filepath.Join(t.TempDir(), ".fiisa"))
		dir := cacheTestFolder(t, w, cacheTestHash("unused"), "1")
		os.Chmod(dir, 0o555)
		t.Cleanup(func() { os.Chmod(dir, 0o777) })
		terminal, _ := cacheCommandTerminal()
		if ee := pruneCache(d, w, nil, false, terminal, cacheTestNever); ee == nil || ee.Code != fiisa.CodeCacheRemoveFailed {
			t.Fatalf("got %v", ee)
		}
	})
}
