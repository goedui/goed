//go:build windows

package install

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

var shell32Notify = syscall.NewLazyDLL("shell32.dll")
var shChangeNotify = shell32Notify.NewProc("SHChangeNotify")

const (
	shcneUpdateItem = 0x00002000
	shcneUpdateDir  = 0x00001000
	shcnfPathW      = 0x0005
)

// notifyShellInstalled refreshes Explorer and Task Manager icon caches for the
// newly installed executable so stale default icons at the same path are cleared.
func notifyShellInstalled(exe string) {
	if exe == "" {
		return
	}
	if p, err := syscall.UTF16PtrFromString(exe); err == nil {
		shChangeNotify.Call(shcneUpdateItem, shcnfPathW, uintptr(unsafe.Pointer(p)), 0)
	}
	if dir, err := syscall.UTF16PtrFromString(filepath.Dir(exe)); err == nil {
		shChangeNotify.Call(shcneUpdateDir, shcnfPathW, uintptr(unsafe.Pointer(dir)), 0)
	}
}
