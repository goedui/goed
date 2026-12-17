//go:build windows

package install

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var getDiskFreeSpaceEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

// DiskSpace queries the available and total bytes of the volume hosting dir.
func DiskSpace(dir string) (freeBytes, totalBytes uint64, ok bool) {
	probe := existingAncestor(dir)
	if probe == "" {
		return 0, 0, false
	}
	ptr, err := syscall.UTF16PtrFromString(probe)
	if err != nil {
		return 0, 0, false
	}
	var avail, total, free uint64
	r1, _, _ := getDiskFreeSpaceEx.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&avail)),
		uintptr(unsafe.Pointer(&total)),
		uintptr(unsafe.Pointer(&free)),
	)
	if r1 == 0 {
		return 0, 0, false
	}
	return avail, total, true
}

func existingAncestor(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" || !filepath.IsAbs(dir) {
		return ""
	}
	clean := filepath.Clean(dir)
	for path := clean; ; path = filepath.Dir(path) {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
	}
	if vol := filepath.VolumeName(clean); vol != "" {
		return vol + `\`
	}
	return ""
}
