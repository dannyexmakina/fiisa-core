//go:build !windows

package fiisa

import (
	"path/filepath"
	"testing"
)

func TestAcquireLock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lock")
	l1, busy, err := acquireLock(p)
	if err != nil || busy || l1 == nil {
		t.Fatalf("first acquireLock = %v, %v, %v", l1, busy, err)
	}
	l2, busy, err := acquireLock(p)
	if err != nil || !busy || l2 != nil {
		t.Fatalf("second acquireLock = %v, %v, %v, want busy", l2, busy, err)
	}
	l1.Release()
	l1.Release()
	l3, busy, err := acquireLock(p)
	if err != nil || busy {
		t.Fatalf("acquireLock after release = %v, %v", busy, err)
	}
	l3.Release()
}

func TestAcquireLockOpenError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "missing", "lock")
	l, busy, err := acquireLock(p)
	if err == nil || busy || l != nil {
		t.Errorf("acquireLock = %v, %v, %v, want error", l, busy, err)
	}
}

func TestReleaseNil(t *testing.T) {
	var l *fileLock
	l.Release()
	(&fileLock{}).Release()
}
