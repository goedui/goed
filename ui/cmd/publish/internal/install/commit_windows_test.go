//go:build windows

package install

import (
	"errors"
	"syscall"
	"testing"
	"time"
)

func TestCommitRetriesOnlyTransientWindowsLocks(t *testing.T) {
	calls, waits := 0, 0
	err := renameWithRetry("stage", "target", func(string, string) error {
		calls++
		if calls < 3 {
			return syscall.Errno(5)
		}
		return nil
	}, func(time.Duration) { waits++ })
	if err != nil || calls != 3 || waits != 2 {
		t.Fatalf("transient lock not retried: %v %d %d", err, calls, waits)
	}
	calls = 0
	permanent := errors.New("invalid directory")
	err = renameWithRetry("stage", "target", func(string, string) error { calls++; return permanent }, func(time.Duration) { t.Fatal("retried permanent error") })
	if !errors.Is(err, permanent) || calls != 1 {
		t.Fatal("permanent error not preserved")
	}
	calls = 0
	err = renameWithRetry("stage", "target", func(string, string) error { calls++; return syscall.Errno(32) }, func(time.Duration) {})
	if err == nil || calls != 6 {
		t.Fatal("retry limit not enforced")
	}
}
