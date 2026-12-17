//go:build windows

package windows

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// Private DirectWrite collections stay alive for the process; no system font install.
type privateFontLoader struct {
	vtable *[4]uintptr
	paths  []string
}
type privateFontEnumerator struct {
	vtable  *[5]uintptr
	factory com
	paths   []string
	index   int
	file    com
	refs    int
	mu      sync.Mutex
}

var privateFonts struct {
	sync.RWMutex
	collections []com
	loaders     []*privateFontLoader
	enumerators map[uintptr]*privateFontEnumerator
}

var privateLoaderVTable = [4]uintptr{
	syscall.NewCallback(fontLoaderQuery), syscall.NewCallback(fontObjectAddRef), syscall.NewCallback(fontObjectAddRef), syscall.NewCallback(fontCreateEnumerator),
}
var privateEnumeratorVTable = [5]uintptr{
	syscall.NewCallback(fontEnumeratorQuery), syscall.NewCallback(fontEnumeratorAddRef), syscall.NewCallback(fontEnumeratorRelease), syscall.NewCallback(fontMoveNext), syscall.NewCallback(fontCurrentFile),
}

func fontObjectAddRef(uintptr) uintptr { return 1 }

func fontLoaderQuery(this, iid, out uintptr) uintptr {
	return fontQuery(this, iid, out, [16]byte{0xe4, 0x20, 0xa9, 0xcc, 0xf0, 0x52, 0x2b, 0x49, 0xbf, 0xa8, 0x29, 0xc7, 0x2e, 0xe0, 0xa4, 0x68})
}
func fontEnumeratorQuery(this, iid, out uintptr) uintptr {
	return fontQuery(this, iid, out, [16]byte{0x4e, 0xad, 0x7c, 0x72, 0xaf, 0xd6, 0x9e, 0x4c, 0x8a, 0x08, 0xd6, 0x95, 0xb1, 0x1c, 0xaa, 0x49})
}
func fontQuery(this, iid, out uintptr, want [16]byte) uintptr {
	if out == 0 || iid == 0 {
		return 0x80004003
	}
	unknown := [16]byte{0, 0, 0, 0, 0, 0, 0, 0, 0xc0, 0, 0, 0, 0, 0, 0, 0x46}
	actual := *(*[16]byte)(unsafe.Pointer(iid))
	*(*uintptr)(unsafe.Pointer(out)) = 0
	if actual != want && actual != unknown {
		return 0x80004002
	}
	*(*uintptr)(unsafe.Pointer(out)) = this
	if want[0] == 0x4e {
		fontEnumeratorAddRef(this)
	}
	return 0
}

func fontCreateEnumerator(this, factory, key, keySize, out uintptr) uintptr {
	if out == 0 {
		return 0x80004003
	}
	loader := (*privateFontLoader)(unsafe.Pointer(this))
	enum := &privateFontEnumerator{vtable: &privateEnumeratorVTable, factory: com(factory), paths: loader.paths, index: -1, refs: 1}
	syscall.SyscallN(com(factory).slot(1), factory)
	ptr := uintptr(unsafe.Pointer(enum))
	privateFonts.Lock()
	if privateFonts.enumerators == nil {
		privateFonts.enumerators = map[uintptr]*privateFontEnumerator{}
	}
	privateFonts.enumerators[ptr] = enum
	privateFonts.Unlock()
	*(*uintptr)(unsafe.Pointer(out)) = ptr
	return 0
}

func fontEnumeratorAddRef(this uintptr) uintptr {
	e := (*privateFontEnumerator)(unsafe.Pointer(this))
	e.mu.Lock()
	defer e.mu.Unlock()
	e.refs++
	return uintptr(e.refs)
}
func fontEnumeratorRelease(this uintptr) uintptr {
	e := (*privateFontEnumerator)(unsafe.Pointer(this))
	e.mu.Lock()
	e.refs--
	refs := e.refs
	e.mu.Unlock()
	if refs == 0 {
		release(e.file)
		release(e.factory)
		privateFonts.Lock()
		delete(privateFonts.enumerators, this)
		privateFonts.Unlock()
	}
	return uintptr(refs)
}
func fontMoveNext(this, out uintptr) uintptr {
	if out == 0 {
		return 0x80004003
	}
	e := (*privateFontEnumerator)(unsafe.Pointer(this))
	e.mu.Lock()
	defer e.mu.Unlock()
	*(*int32)(unsafe.Pointer(out)) = 0
	release(e.file)
	e.file = 0
	e.index++
	if e.index >= len(e.paths) {
		return 0
	}
	path := utf16Ptr(e.paths[e.index])
	hr, _, _ := syscall.SyscallN(e.factory.slot(7), uintptr(e.factory), uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&e.file)))
	runtime.KeepAlive(path)
	if hresult(hr).failed() {
		return hr
	}
	*(*int32)(unsafe.Pointer(out)) = 1
	return 0
}
func fontCurrentFile(this, out uintptr) uintptr {
	if out == 0 {
		return 0x80004003
	}
	e := (*privateFontEnumerator)(unsafe.Pointer(this))
	e.mu.Lock()
	defer e.mu.Unlock()
	*(*uintptr)(unsafe.Pointer(out)) = uintptr(e.file)
	if e.file == 0 {
		return 0x80004005
	}
	syscall.SyscallN(e.file.slot(1), uintptr(e.file))
	return 0
}

func RegisterFontFiles(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			return fmt.Errorf("font file unavailable: %s", path)
		}
	}
	factory, err := dwriteCreateFactory()
	if err != nil {
		return err
	}
	defer release(factory)
	loader := &privateFontLoader{vtable: &privateLoaderVTable, paths: append([]string(nil), paths...)}
	ptr := uintptr(unsafe.Pointer(loader))
	// Keep the callback receiver pinned by reachability before DirectWrite retains it.
	privateFonts.Lock()
	privateFonts.loaders = append(privateFonts.loaders, loader)
	privateFonts.Unlock()
	hr, _, _ := syscall.SyscallN(factory.slot(5), uintptr(factory), ptr)
	if hresult(hr).failed() {
		return fmt.Errorf("RegisterFontCollectionLoader: %v", hresult(hr))
	}
	var collection com
	hr, _, _ = syscall.SyscallN(factory.slot(4), uintptr(factory), ptr, 0, 0, uintptr(unsafe.Pointer(&collection)))
	runtime.KeepAlive(loader)
	if hresult(hr).failed() || collection == 0 {
		return fmt.Errorf("CreateCustomFontCollection: %v", hresult(hr))
	}
	privateFonts.Lock()
	privateFonts.collections = append(privateFonts.collections, collection)
	privateFonts.Unlock()
	return nil
}

func collectionHasFamily(collection com, name string) bool {
	if collection == 0 {
		return false
	}
	var index uint32
	var exists int32
	namePtr := utf16Ptr(name)
	hr, _, _ := syscall.SyscallN(collection.slot(idxFindFamilyName), uintptr(collection), uintptr(unsafe.Pointer(namePtr)), uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&exists)))
	runtime.KeepAlive(namePtr)
	return !hresult(hr).failed() && exists != 0
}

func privateFontCollection(name string) com {
	privateFonts.RLock()
	defer privateFonts.RUnlock()
	for _, collection := range privateFonts.collections {
		if collectionHasFamily(collection, name) {
			return collection
		}
	}
	return 0
}

func fontCollectionForFamily(factory com, name string) com {
	if collection := privateFontCollection(name); collection != 0 {
		return collection
	}
	return systemFontCollection(factory)
}

// Unregister callbacks before ExitProcess; Windows may otherwise call Go after shutdown.
func ReleaseFontFiles() {
	privateFonts.Lock()
	collections, loaders := privateFonts.collections, privateFonts.loaders
	privateFonts.collections, privateFonts.loaders = nil, nil
	privateFonts.Unlock()
	fontFamiliesMu.Lock()
	families := fontFamilies
	fontFamilies, glyphCoverage = map[string]com{}, map[string]bool{}
	fontFamiliesMu.Unlock()
	for _, family := range families {
		release(family)
	}
	for _, collection := range collections {
		release(collection)
	}
	if factory, err := dwriteCreateFactory(); err == nil {
		for _, loader := range loaders {
			syscall.SyscallN(factory.slot(6), uintptr(factory), uintptr(unsafe.Pointer(loader)))
			runtime.KeepAlive(loader)
		}
		release(factory)
	}
}
