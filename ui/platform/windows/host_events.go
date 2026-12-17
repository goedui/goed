//go:build windows

package windows

import "unsafe"

func (h *host) handle(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmSetCursor:
		if wParam == hwnd && uint16(lParam) == htClient && h.setClientCursor() {
			return 1
		}
		h.cursor.inside = false
	case wmNcCalcSize:
		return h.handleNcCalcSize(wParam, lParam)
	case wmNcHitTest:
		return h.hitFromLParam(lParam)
	case wmNcActivate:
		h.active = wParam != 0
		h.syncFrame()
		h.requestFrame()
		return 1
	case wmNcPaint:
		return 0
	case wmNcMouseMove:
		h.trackNCLeave()
		h.setHover(hitToCaption(h.hitFromLParam(lParam)))
		return 0
	case wmNcLButtonDown:
		cap := hitToCaption(wParam)
		if cap != 0 {
			h.setPressed(cap)
			return 0
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	case wmNcLButtonUp:
		cap := hitToCaption(h.hitFromLParam(lParam))
		pressed := h.pressed
		h.setPressed(0)
		if cap != 0 && cap == pressed {
			h.runCaption(cap)
			return 0
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	case wmNcLButtonDblClk:
		if wParam == htCaption {
			h.runCaption(2)
			return 0
		}
		return 0
	case wmNcMouseLeave:
		h.tracking = false
		h.setHover(0)
		h.setPressed(0)
		return 0
	case wmMouseMove:
		if h.hover != 0 || h.pressed != 0 {
			h.setHover(0)
			h.setPressed(0)
		}
		// 拖出文件时 DoDragDrop 会 ReleaseCapture，松手消息可能落到别的窗口。
		// MK_LBUTTON 是 wParam 的最低位；以这一帧的按键状态为准，避免按钮
		// 已经松开还被当成按住。
		if wParam&0x0001 == 0 {
			h.pointerDown = false
		}
		h.trackClientLeave()
		x, y := h.clientDIP(lParam)
		h.emitPointer(x, y, h.pointerDown, false)
		return 0
	case wmLButtonDown:
		h.pointerDown = true
		procSetCapture.Call(hwnd)
		x, y := h.clientDIP(lParam)
		h.emitPointer(x, y, true, false)
		return 0
	case wmLButtonUp:
		wasDown := h.pointerDown
		h.pointerDown = false
		procReleaseCapture.Call()
		x, y := h.clientDIP(lParam)
		h.emitPointer(x, y, false, wasDown)
		return 0
	case wmRButtonDown:
		x, y := h.clientDIP(lParam)
		h.emitRightPointer(x, y, true)
		return 0
	case wmRButtonUp:
		x, y := h.clientDIP(lParam)
		h.emitRightPointer(x, y, false)
		return 0
	case wmMButtonDown:
		x, y := h.clientDIP(lParam)
		if h.opts.MiddlePointer != nil {
			h.opts.MiddlePointer(x, y)
		}
		return 0
	case wmMouseLeave:
		h.clientTracking = false
		h.pointerDown = false
		h.emitPointer(-1, -1, false, false)
		return 0
	case wmMouseWheel:
		x, y := h.clientDIPFromScreen(lParam)
		delta := float32(int16(wParam>>16)) / 120
		if wParam&0x0008 != 0 {
			if h.opts.CtrlWheel != nil {
				h.opts.CtrlWheel(x, y, delta)
				h.requestFrame()
			}
		} else if h.opts.Wheel != nil {
			h.opts.Wheel(x, y, delta)
			h.requestFrame()
		}
		return 0
	case wmKeyDown, wmSysKeyDown:
		h.handleKeyDown(int(wParam), lParam)
		return 0
	case wmKeyUp, wmSysKeyUp:
		h.emitKey(int(wParam), 0, false)
		return 0
	case wmImeSetContext:
		// 应用自己画预编辑串时，让系统别画内联组合窗（候选窗照常显示）。
		if h.opts.Composition != nil {
			lParam &^= iscShowUICompositionWindow
		}
	case wmImeStartComposition:
		h.keyboard.composing = true
		if h.syncComposition(0) {
			return 0
		}
	case wmImeComposition:
		if h.syncComposition(lParam) {
			return 0
		}
		// 带 GCS_RESULTSTR 的那次继续交给 DefWindowProc：
		// 它生成 WM_IME_CHAR → WM_CHAR，上屏文本走正常输入通路。
	case wmImeEndComposition:
		h.endComposition()
		return 0
	case wmImeChar:
		// DefWindowProc does not reliably forward IME control characters.
		if wParam == '\r' || wParam == '\n' {
			h.emitUTF16(uint16(wParam))
			return 0
		}
	case wmChar, wmSysChar:
		h.emitUTF16(uint16(wParam))
		return 0
	case wmKillFocus:
		h.endComposition()
		h.keyboard = keyboardState{}
		h.charHigh = 0
	case wmDropFiles:
		if h.opts.DropFiles != nil {
			if paths := queryDroppedFiles(wParam); len(paths) > 0 {
				h.opts.DropFiles(paths)
				h.requestFrame()
			}
		}
		return 0
	case wmAppPost:
		postedMu.Lock()
		fn := posted[wParam]
		delete(posted, wParam)
		postedMu.Unlock()
		if fn != nil {
			fn()
			h.requestFrame()
		}
		return 0
	case wmActivate:
		h.active = uint16(wParam) != 0 // 高位只表示窗口是否最小化。
		h.syncFrame()
		h.requestFrame()
		return 0
	case wmEraseBkgnd:
		return 1
	case wmWindowPosChanged:
		// SetWindowRgn also sends this when the shape changes without a resize.
		if h.border.outlineReady {
			h.border.outlineReady = false
			h.requestFrame()
		}
	case wmSize:
		if wParam != sizeMinimized {
			h.maximized = wParam == sizeMaximized
			h.syncClientSize()
			h.requestFrame()
		}
		return 0
	case wmDpiChanged:
		if lParam != 0 {
			r := (*rect)(unsafe.Pointer(lParam))
			procSetWindowPos.Call(
				hwnd,
				0,
				uintptr(r.left),
				uintptr(r.top),
				uintptr(r.right-r.left),
				uintptr(r.bottom-r.top),
				swpNoZOrder|swpNoActivate,
			)
		}
		h.syncClientSize()
		h.applyDWM()
		procInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmPaint:
		var ps [80]byte
		procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps[0])))
		h.paint()
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps[0])))
		return 0
	case wmClose:
		if h.opts.Close != nil && !h.opts.Close() {
			return 0
		}
	case wmDestroy:
		h.releaseTarget()
		delete(hosts, hwnd)
		// 走 setHandle：这步之后后台循环（光标闪烁 / 动画）还会再调一两次
		// requestFrame，读的就是这个字段。
		h.setHandle(0)
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	h := hosts[hwnd]
	if h == nil && creating != nil {
		creating.hwnd = hwnd
		hosts[hwnd] = creating
		h = creating
	}
	if h != nil {
		return h.handle(hwnd, uint32(msg), wParam, lParam)
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}
