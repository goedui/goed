//go:build windows

package winicon

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var beginUpdate = kernel32.NewProc("BeginUpdateResourceW")
var updateResource = kernel32.NewProc("UpdateResourceW")
var endUpdate = kernel32.NewProc("EndUpdateResourceW")

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	// LANG_NEUTRAL ensures Explorer, Task Manager, and LoadImage locate the
	// icon and version resources reliably regardless of Windows UI language.
	langNeutral = 0x0000
)

func Stamp(exe string, ico []byte) error {
	return StampWithMeta(exe, ico, VersionInfo{})
}

func StampWithMeta(exe string, ico []byte, info VersionInfo) error {
	var entries []entry
	var err error
	if len(ico) > 0 {
		entries, err = parse(ico)
		if err != nil {
			return err
		}
	}
	var ver []byte
	if !info.empty() {
		ver = buildVersionResource(info)
	}
	if len(entries) == 0 && len(ver) == 0 {
		return nil
	}
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(100<<uint(attempt-1)) * time.Millisecond)
		}
		err = stampOnce(exe, entries, ver)
		if err == nil {
			return nil
		}
	}
	return err
}

func stampOnce(exe string, entries []entry, ver []byte) error {
	path, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	h, _, callErr := beginUpdate.Call(uintptr(unsafe.Pointer(path)), 0)
	if h == 0 {
		return fmt.Errorf("BeginUpdateResource: %w", callErr)
	}
	committed := false
	defer func() {
		if !committed {
			endUpdate.Call(h, 1)
		}
	}()
	write := func(typ, id uintptr, data []byte) error {
		r, _, err := updateResource.Call(h, typ, id, langNeutral, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
		if r == 0 {
			return fmt.Errorf("UpdateResource: %w", err)
		}
		return nil
	}
	if len(entries) > 0 {
		for i, e := range entries {
			if err := write(rtIcon, uintptr(i+1), e.data); err != nil {
				return err
			}
		}
		if err := write(rtGroupIcon, 1, group(entries)); err != nil {
			return err
		}
	}
	if len(ver) > 0 {
		if err := write(rtVersion, 1, ver); err != nil {
			return err
		}
	}
	if r, _, err := endUpdate.Call(h, 0); r == 0 {
		return fmt.Errorf("EndUpdateResource: %w", err)
	}
	committed = true
	return nil
}
