//go:build !windows

package install

import "os"

func commitDirectory(stage, target string) error { return os.Rename(stage, target) }
