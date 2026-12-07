//go:build windows

package windows

import (
	"runtime"
	"syscall"
	"unsafe"

	"github.com/goedui/goed/ui/renderer"
)

const (
	dwmwaBorderColor = 34
	dwmwaColorNone   = uint32(0xFFFFFFFE)

	nullRegion = 1
	rgnAnd     = 1
	rgnDiff    = 4
	rgnCopy    = 5
)

var (
	modGdi32          = syscall.NewLazyDLL("gdi32.dll")
	procGetWindowRgn  = modUser32.NewProc("GetWindowRgn")
	procCreateRectRgn = modGdi32.NewProc("CreateRectRgn")
	procCombineRgn    = modGdi32.NewProc("CombineRgn")
	procOffsetRgn     = modGdi32.NewProc("OffsetRgn")
	procGetRegionData = modGdi32.NewProc("GetRegionData")
	procDeleteObject  = modGdi32.NewProc("DeleteObject")
)

type windowBorder struct {
	unsupported  bool
	colorSet     bool
	color        uint32
	outline      []rect
	outlineReady bool
}

func (b *windowBorder) setNative(hwnd uintptr, color uint32) bool {
	if b.unsupported {
		return false
	}
	if b.colorSet && b.color == color {
		return true
	}
	hr, _, _ := procDwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&color)), unsafe.Sizeof(color))
	runtime.KeepAlive(color)
	if hresult(hr).failed() {
		b.unsupported = true
		return false
	}
	b.color, b.colorSet = color, true
	return true
}

// Light windows get a subtle client outline so white content is distinguishable
// from the desktop. Dark windows keep the native frame and shadow untouched.
func (h *host) updateWindowBorder() renderer.Color {
	h.border.setNative(h.hwnd, dwmwaColorNone)
	if h.opts.NoWindowBorder || h.maximized {
		return renderer.Color{}
	}
	dark := h.opts.Dark
	if h.opts.DarkMode != nil {
		dark = h.opts.DarkMode()
	}
	if dark {
		return renderer.Color{}
	}
	switch {
	case h.active:
		return renderer.RGB(184, 188, 196)
	default:
		return renderer.RGB(214, 217, 223)
	}
}

func (h *host) paintWindowBorder(color renderer.Color) {
	if !h.border.outlineReady {
		h.border.outline = windowRegionOutline(h.hwnd)
		h.border.outlineReady = true
	}
	// In a restored window WM_NCCALCSIZE aligns the client and window origins.
	px := 96 / h.dpi
	if outline := h.border.outline; len(outline) > 0 {
		for _, r := range outline {
			h.ctx.FillRect(float32(r.left)*px, float32(r.top)*px,
				float32(r.right-r.left)*px, float32(r.bottom-r.top)*px, color)
		}
		return
	}
	// Windows without an explicit region have a rectangular client area.
	w, ht := h.ctx.Width(), h.ctx.Height()
	h.ctx.FillRect(0, 0, w, px, color)
	h.ctx.FillRect(0, ht-px, w, px, color)
	h.ctx.FillRect(0, px, px, ht-2*px, color)
	h.ctx.FillRect(w-px, px, px, ht-2*px, color)
}

func windowRegionOutline(hwnd uintptr) []rect {
	shape, _, _ := procCreateRectRgn.Call(0, 0, 0, 0)
	if shape == 0 {
		return nil
	}
	defer procDeleteObject.Call(shape)
	if kind, _, _ := procGetWindowRgn.Call(hwnd, shape); kind <= nullRegion {
		return nil
	}
	return insetRegionOutline(shape)
}

func insetRegionOutline(shape uintptr) []rect {
	inner, _, _ := procCreateRectRgn.Call(0, 0, 0, 0)
	if inner == 0 {
		return nil
	}
	defer procDeleteObject.Call(inner)
	shifted, _, _ := procCreateRectRgn.Call(0, 0, 0, 0)
	if shifted == 0 {
		return nil
	}
	defer procDeleteObject.Call(shifted)
	if kind, _, _ := procCombineRgn.Call(inner, shape, 0, rgnCopy); kind == 0 {
		return nil
	}
	// Keep only interior pixels with a neighbor in all four directions.
	for _, step := range [...]point{{x: -1}, {x: 1}, {y: -1}, {y: 1}} {
		if kind, _, _ := procCombineRgn.Call(shifted, shape, 0, rgnCopy); kind == 0 {
			return nil
		}
		if kind, _, _ := procOffsetRgn.Call(shifted, uintptr(step.x), uintptr(step.y)); kind == 0 {
			return nil
		}
		if kind, _, _ := procCombineRgn.Call(inner, inner, shifted, rgnAnd); kind == 0 {
			return nil
		}
	}
	if kind, _, _ := procCombineRgn.Call(shifted, shape, inner, rgnDiff); kind <= nullRegion {
		return nil
	}
	return regionRects(shifted)
}

func regionRects(region uintptr) []rect {
	const headerBytes = 32 // sizeof(RGNDATAHEADER)
	const rectBytes = unsafe.Sizeof(rect{})
	size, _, _ := procGetRegionData.Call(region, 0, 0)
	if size <= headerBytes || (size-headerBytes)%rectBytes != 0 {
		return nil
	}
	buf := make([]rect, size/rectBytes)
	got, _, _ := procGetRegionData.Call(region, size, uintptr(unsafe.Pointer(&buf[0])))
	if got != size {
		return nil
	}
	return buf[headerBytes/rectBytes:]
}
