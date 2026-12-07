//go:build windows

package windows

import (
	"runtime"
	"syscall"
	"unsafe"
)

// IDWriteFactory2 and color glyph drawing were introduced in Windows 8.1.
// Query the actual factory so compatibility shims and platform updates work too.
func supportsColorFonts(factory com) bool {
	if factory == 0 {
		return false
	}
	iid := guid{0x0439fc60, 0xca44, 0x4994, [8]byte{0x8d, 0xee, 0x3a, 0x9a, 0xf7, 0xb7, 0x32, 0xec}}
	var newer com
	hr, _, _ := syscall.SyscallN(factory.slot(0), uintptr(factory),
		uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&newer)))
	runtime.KeepAlive(iid)
	if hresult(hr).failed() || newer == 0 {
		return false
	}
	release(newer)
	return true
}

func textDrawOptions(colorFonts bool) uintptr {
	options := uintptr(d2dDrawTextClip)
	if colorFonts {
		options |= d2dDrawTextEnableColorFont
	}
	return options
}

const d2dErrRecreateTarget = 0x8899000C

type renderFailureState struct {
	consecutive int
	last        uint32
}

// Only device loss is recoverable by recreating a target. Repeated device loss
// is bounded too; an unsupported draw operation must never spin WM_PAINT.
func (s *renderFailureState) record(hr uint32) (retry, report bool) {
	if !hresult(hr).failed() {
		*s = renderFailureState{}
		return false, false
	}
	s.consecutive++
	report = s.consecutive == 1 || s.last != hr
	s.last = hr
	return hr == d2dErrRecreateTarget && s.consecutive <= 3, report
}
