//go:build windows

package install

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// Newly extracted executables may be briefly held by Windows scanners/indexers.
func commitDirectory(stage, target string) error {
	return renameWithRetry(stage, target, os.Rename, time.Sleep)
}
func renameWithRetry(stage, target string, rename func(string, string) error, sleep func(time.Duration)) error {
	var err error
	for attempt := 0; attempt < 6; attempt++ {
		err = rename(stage, target)
		if err == nil {
			return nil
		}
		if !errors.Is(err, syscall.Errno(5)) && !errors.Is(err, syscall.Errno(32)) {
			return err
		}
		if attempt < 5 {
			sleep(time.Duration(100<<attempt) * time.Millisecond)
		}
	}
	return err
}
