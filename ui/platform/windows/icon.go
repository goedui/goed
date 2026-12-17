//go:build windows

package windows

import (
	"runtime"
	"unsafe"
)

const (
	iconSmall      = 0
	iconBig        = 1
	lrDefaultColor = 0
	gclpHIcon      = -14
	gclpHIconSm    = -34
)

func createIcon(bits []byte, size int) uintptr {
	if len(bits) == 0 || size <= 0 {
		return 0
	}
	h, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&bits[0])),
		uintptr(len(bits)),
		1,
		0x00030000,
		uintptr(size),
		uintptr(size),
		lrDefaultColor,
	)
	runtime.KeepAlive(bits)
	return h
}

func destroyIcon(h uintptr) {
	if h != 0 {
		procDestroyIcon.Call(h)
	}
}

// prepareIcons resolves the window icons before RegisterClassExW so the window
// class itself (GCLP_HICON / GCLP_HICONSM) carries the application icon instead
// of the generic IDI_APPLICATION placeholder shown in Task Manager.
func (h *host) prepareIcons() (big, small uintptr) {
	if h.iconSm == 0 {
		h.iconSm = createIcon(h.opts.Icon16, 16)
	}
	if h.iconSm == 0 {
		h.iconSm = loadModuleIcon(h.instance, 16)
	}
	if h.iconBg == 0 {
		h.iconBg = createIcon(h.opts.Icon32, 32)
	}
	if h.iconBg == 0 {
		h.iconBg = loadModuleIcon(h.instance, 32)
	}
	big = h.iconBg
	if big == 0 {
		big = loadIcon(idiApplication)
	}
	small = h.iconSm
	if small == 0 {
		small = loadIcon(idiApplication)
	}
	return big, small
}

func (h *host) applyIcons() {
	if h.hwnd == 0 {
		return
	}
	h.prepareIcons()
	if h.iconSm != 0 {
		setClassLongPtr(h.hwnd, gclpHIconSm, h.iconSm)
		procSendMessageW.Call(h.hwnd, wmSetIcon, iconSmall, h.iconSm)
	}
	if h.iconBg != 0 {
		setClassLongPtr(h.hwnd, gclpHIcon, h.iconBg)
		procSendMessageW.Call(h.hwnd, wmSetIcon, iconBig, h.iconBg)
	}
}

func (h *host) releaseIcons() {
	if h.hwnd != 0 {
		fallback := loadIcon(idiApplication)
		if h.iconSm != 0 {
			setClassLongPtr(h.hwnd, gclpHIconSm, fallback)
		}
		if h.iconBg != 0 {
			setClassLongPtr(h.hwnd, gclpHIcon, fallback)
		}
	}
	if h.iconSm != 0 {
		destroyIcon(h.iconSm)
		h.iconSm = 0
	}
	if h.iconBg != 0 {
		destroyIcon(h.iconBg)
		h.iconBg = 0
	}
}
