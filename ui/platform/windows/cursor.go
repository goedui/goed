//go:build windows

package windows

import (
	"unsafe"

	"github.com/goedui/goed/ui/runtime"
)

type pointerCursor struct {
	x, y              float32
	inside            bool
	current           runtime.CursorShape
	arrow, link, text uintptr
}

func (h *host) setClientCursor() bool {
	if h.opts.Cursor == nil && h.opts.HandCursor == nil {
		return false
	}
	var pt point
	if ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return false
	}
	if ok, _, _ := procScreenToClient.Call(h.hwnd, uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return false
	}
	h.cursor.x, h.cursor.y = wheelClientDIP(pt.x, pt.y, 0, 0, h.dpi)
	h.cursor.inside = true
	// WM_SETCURSOR must set the cursor even when our cached shape is unchanged.
	h.syncCursor(true)
	return true
}

func (h *host) syncCursor(force bool) {
	c := &h.cursor
	if !c.inside || h.opts.Cursor == nil && h.opts.HandCursor == nil {
		return
	}
	next := h.opts.Cursor.Resolve(c.x, c.y, h.opts.HandCursor)
	if !force && next == c.current {
		return
	}
	shape := &c.arrow
	id := uintptr(idcArrow)
	switch next {
	case runtime.CursorHand:
		shape, id = &c.link, idcHand
	case runtime.CursorText:
		shape, id = &c.text, idcIBeam
	}
	if *shape == 0 {
		// LoadCursorW returns shared system cursors; they must not be destroyed.
		*shape = loadCursor(id)
	}
	if *shape != 0 {
		procSetCursor.Call(*shape)
		c.current = next
	}
}
