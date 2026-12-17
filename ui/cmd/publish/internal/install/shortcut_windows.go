//go:build windows

package install

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

var (
	ole32          = syscall.NewLazyDLL("ole32.dll")
	coInitialize   = ole32.NewProc("CoInitializeEx")
	coUninitialize = ole32.NewProc("CoUninitialize")
	coCreate       = ole32.NewProc("CoCreateInstance")
	coFree         = ole32.NewProc("CoTaskMemFree")
	knownFolder    = syscall.NewLazyDLL("shell32.dll").NewProc("SHGetKnownFolderPath")
	shellLinkClass = guid{0x00021401, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	shellLinkIID   = guid{0x000214f9, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	persistFileIID = guid{0x0000010b, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	desktopID      = guid{0xb4bfcc3a, 0xdb2c, 0x424c, [8]byte{0xb0, 0x29, 0x7f, 0xe9, 0x9a, 0x87, 0xc6, 0x41}}
	programsID     = guid{0xa77f5d77, 0x2e2b, 0x44c3, [8]byte{0xa6, 0xa2, 0xab, 0xa6, 0x01, 0x05, 0x4a, 0x51}}
)

func hresult(value uintptr) error {
	if int32(value) < 0 {
		return fmt.Errorf("Windows HRESULT 0x%08X", uint32(value))
	}
	return nil
}
func method(object unsafe.Pointer, index int, args ...uintptr) uintptr {
	table := *(*unsafe.Pointer)(object)
	address := *(*uintptr)(unsafe.Add(table, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	value, _, _ := syscall.SyscallN(address, append([]uintptr{uintptr(object)}, args...)...)
	return value
}
func folder(id *guid) (string, error) {
	var path *uint16
	result, _, _ := knownFolder.Call(uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&path)))
	if err := hresult(result); err != nil {
		return "", err
	}
	defer coFree.Call(uintptr(unsafe.Pointer(path)))
	length := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(path), uintptr(length)*2)) != 0 {
		length++
	}
	return syscall.UTF16ToString(unsafe.Slice(path, length)), nil
}
func makeLink(path, target, working, icon string) error {
	var link unsafe.Pointer
	result, _, _ := coCreate.Call(uintptr(unsafe.Pointer(&shellLinkClass)), 0, 1, uintptr(unsafe.Pointer(&shellLinkIID)), uintptr(unsafe.Pointer(&link)))
	if err := hresult(result); err != nil {
		return err
	}
	defer method(link, 2)
	set := func(index int, text string, extra ...uintptr) error {
		value, err := syscall.UTF16PtrFromString(text)
		if err != nil {
			return err
		}
		result := method(link, index, append([]uintptr{uintptr(unsafe.Pointer(value))}, extra...)...)
		runtime.KeepAlive(value)
		return hresult(result)
	}
	if err := set(20, target); err != nil {
		return err
	}
	if err := set(9, working); err != nil {
		return err
	}
	if err := set(17, icon, 0); err != nil {
		return err
	}
	if err := hresult(method(link, 15, 1)); err != nil {
		return err
	}
	var persist unsafe.Pointer
	if err := hresult(method(link, 0, uintptr(unsafe.Pointer(&persistFileIID)), uintptr(unsafe.Pointer(&persist)))); err != nil {
		return err
	}
	defer method(persist, 2)
	value, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	result = method(persist, 6, uintptr(unsafe.Pointer(value)), 1)
	runtime.KeepAlive(value)
	return hresult(result)
}

func writeLink(path string, write func(string) error) (func(), error) {
	var undo func()
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s 不是常规文件，无法覆盖", path)
		}
		backup, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("无法读取已有快捷方式 %s: %w", path, readErr)
		}
		mode := info.Mode().Perm()
		undo = func() { _ = os.WriteFile(path, backup, mode) }
	} else if !os.IsNotExist(err) {
		return nil, err
	} else {
		undo = func() { _ = os.Remove(path) }
	}
	if err = write(path); err != nil {
		return undo, err
	}
	return undo, nil
}

// CreateLinks calls IShellLinkW directly; no scripts, shell commands or extra libraries.
func CreateLinks(target, dir, name, icon string, desktop, startMenu bool) (func(), error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	result, _, _ := coInitialize.Call(0, 2)
	if err := hresult(result); err != nil {
		return nil, err
	}
	defer coUninitialize.Call()
	var undos []func()
	rollback := func() {
		for i := len(undos) - 1; i >= 0; i-- {
			undos[i]()
		}
	}
	for _, item := range []struct {
		enabled bool
		id      *guid
	}{{desktop, &desktopID}, {startMenu, &programsID}} {
		if !item.enabled {
			continue
		}
		base, err := folder(item.id)
		if err != nil {
			return rollback, err
		}
		path := filepath.Join(base, name+".lnk")
		undo, err := writeLink(path, func(dst string) error {
			return makeLink(dst, target, dir, icon)
		})
		if undo != nil {
			undos = append(undos, undo)
		}
		if err != nil {
			return rollback, err
		}
	}
	return rollback, nil
}
