//go:build !windows

package install

// DiskSpace reports volume capacity on Windows; other hosts omit live disk telemetry.
func DiskSpace(string) (freeBytes, totalBytes uint64, ok bool) {
	return 0, 0, false
}
