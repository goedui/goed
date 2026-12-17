//go:build js && wasm

package web

import (
	"math"
	"syscall/js"
	"time"

	"github.com/goedui/goed/ui/runtime"
)

type pointerGesture struct {
	active, touch, direct, moved, context bool
	id                                    int
	axis                                  byte
	startX, startY, lastX, lastY          float32
	hold                                  *time.Timer
	velocity                              velocityTracker
	stopOnly                              bool
	pan                                   runtime.PanGesture
}

const touchSlop = 8

func (h *host) emitPointer(x, y float32, down, click bool) {
	h.cursor.x, h.cursor.y = x, y
	h.cursor.inside = x >= 0 && y >= 0 && x < h.ctx.Width() && y < h.ctx.Height()
	if h.opts.Pointer != nil {
		h.opts.Pointer(x, y, down, click)
	}
	h.syncCursor()
	if click || down {
		h.requestFrame()
	}
}

func (h *host) emitRightPointer(x, y float32, down bool) {
	if h.opts.RightPointer != nil {
		h.opts.RightPointer(x, y, down)
	}
	if down {
		h.requestFrame()
	}
}

func (h *host) emitPan(x, y, dx, dy float32) bool {
	if dx == 0 && dy == 0 {
		return false
	}
	if h.opts.Pan != nil {
		if !h.opts.Pan(x, y, dx, dy) {
			return false
		}
	} else if dy != 0 && h.opts.Wheel != nil {
		h.opts.Wheel(x, y, -dy/60)
	} else {
		return false
	}
	h.requestFrame()
	return true
}

func (h *host) clearHover() {
	if h.hovering {
		h.hovering = false
		h.emitPointer(-1, -1, false, false)
	}
}

func (h *host) pointerPos(e js.Value) (float32, float32, bool) {
	r := h.canvas.Call("getBoundingClientRect")
	x := e.Get("clientX").Float() - r.Get("left").Float()
	y := e.Get("clientY").Float() - r.Get("top").Float()
	w, ht := r.Get("width").Float(), r.Get("height").Float()
	if w <= 0 || ht <= 0 {
		return -1, -1, false
	}
	return float32(x/w) * h.ctx.Width(), float32(y/ht) * h.ctx.Height(), x >= 0 && y >= 0 && x < w && y < ht
}

func (h *host) onPointerDown(_ js.Value, args []js.Value) any {
	e := args[0]
	button := e.Get("button").Int()
	id := e.Get("pointerId").Int()
	touch := e.Get("pointerType").String() == "touch"
	if h.pointer.active {
		if touch && h.pointer.touch && h.pointer.id != id {
			h.cancelPointer()
		}
		return nil
	}
	if touch && !e.Get("isPrimary").Bool() {
		return nil
	}
	x, y, inside := h.pointerPos(e)
	if !inside {
		return nil
	}
	interrupted := h.momentum.active && (h.momentumPan.Contains == nil || h.momentumPan.Contains(x, y))
	h.stopMomentum()
	if button == 2 && !touch {
		e.Call("preventDefault")
		h.emitRightPointer(x, y, true)
		return nil
	}
	if button == 1 && !touch {
		e.Call("preventDefault")
		if h.opts.MiddlePointer != nil {
			h.opts.MiddlePointer(x, y)
		}
		return nil
	}
	if button != 0 {
		return nil
	}
	e.Call("preventDefault")
	direct := !touch || h.opts.TouchDragTarget != nil && h.opts.TouchDragTarget(x, y)
	h.pointer = pointerGesture{active: true, touch: touch, direct: direct, id: id, startX: x, startY: y, lastX: x, lastY: y}
	h.pointer.stopOnly = touch && interrupted && !direct
	h.pointer.velocity.add(0, eventTime(e))
	if !direct && h.opts.BeginPan != nil {
		h.pointer.pan = h.opts.BeginPan(x, y)
	}
	if direct {
		h.hovering = true
		h.emitPointer(x, y, true, false)
		h.positionInput(x, y)
		h.syncInputFocus(true)
	} else {
		h.clearHover()
		if h.opts.ContextMenu != nil {
			h.pointer.hold = time.AfterFunc(500*time.Millisecond, func() {
				if h.pointer.active && h.pointer.id == id {
					h.openTouchContextMenu()
				}
			})
		}
	}
	return nil
}

func (h *host) onPointerMove(_ js.Value, args []js.Value) any {
	e := args[0]
	p := &h.pointer
	if p.active && e.Get("pointerId").Int() != p.id {
		return nil
	}
	x, y, inside := h.pointerPos(e)
	if !p.active {
		if !inside {
			h.clearHover()
		} else if e.Get("pointerType").String() != "touch" {
			h.hovering = true
			h.emitPointer(x, y, false, false)
		}
		return nil
	}
	if !p.touch && e.Get("isTrusted").Bool() && e.Get("buttons").Int()&1 == 0 {
		h.cancelPointer()
		return nil
	}
	dx := math.Abs(float64(x - p.startX))
	dy := math.Abs(float64(y - p.startY))
	if !p.moved && max(dx, dy) >= touchSlop {
		p.moved = true
		h.stopHold()
		if dx > dy {
			p.axis = 'x'
		} else {
			p.axis = 'y'
		}
	}
	switch {
	case p.direct:
		h.emitPointer(x, y, true, false)
	case p.moved && !p.context:
		h.moveTouch(p, x, y, eventTime(e))
	}
	return nil
}

func (h *host) onPointerUp(_ js.Value, args []js.Value) any {
	e := args[0]
	x, y, inside := h.pointerPos(e)
	if e.Get("button").Int() == 2 {
		h.emitRightPointer(x, y, false)
		return nil
	}
	p := h.pointer
	if !p.active || e.Get("pointerId").Int() != p.id || e.Get("button").Int() != 0 {
		return nil
	}
	h.stopHold()
	h.pointer = pointerGesture{}
	click := inside && !p.stopOnly && (!p.touch || !p.moved && !p.context &&
		max(math.Abs(float64(x-p.startX)), math.Abs(float64(y-p.startY))) < touchSlop)
	if !p.direct && click {
		h.hovering = true
		h.emitPointer(x, y, true, false)
	}
	if p.direct || click {
		h.emitPointer(x, y, false, click)
		if click {
			h.positionInput(x, y)
			h.syncInputFocus(true)
		}
	}
	if p.touch || !inside {
		h.clearHover()
	}
	if p.touch && p.moved && !p.direct && !p.context {
		h.moveTouch(&p, x, y, eventTime(e))
		h.startMomentum(&p, eventTime(e))
	}
	return nil
}

func (h *host) onPointerCancel(_ js.Value, args []js.Value) any {
	if h.pointer.active && args[0].Get("pointerId").Int() == h.pointer.id {
		h.cancelPointer()
	}
	return nil
}

func (h *host) cancelPointer() {
	h.stopMomentum()
	h.stopHold()
	p := h.pointer
	h.pointer = pointerGesture{}
	if p.active && p.direct {
		h.hovering = false
		h.emitPointer(-1, -1, false, false)
	}
	h.clearHover()
}

func (h *host) stopHold() {
	if h.pointer.hold != nil {
		h.pointer.hold.Stop()
		h.pointer.hold = nil
	}
}

func (h *host) onContextMenu(_ js.Value, args []js.Value) any {
	args[0].Call("preventDefault")
	h.openTouchContextMenu()
	return nil
}

func (h *host) openTouchContextMenu() {
	p := &h.pointer
	if p.active && p.touch && !p.direct && !p.moved && !p.context && h.opts.ContextMenu != nil {
		p.context = h.opts.ContextMenu(p.startX, p.startY)
		if p.context {
			h.syncInputFocus(false)
			h.requestFrame()
		}
	}
}

func (h *host) onWheel(_ js.Value, args []js.Value) any {
	h.stopMomentum()
	e := args[0]
	e.Call("preventDefault")
	x, y, _ := h.pointerPos(e)
	dx, dy := e.Get("deltaX").Float(), e.Get("deltaY").Float()
	if e.Get("ctrlKey").Bool() {
		if h.opts.CtrlWheel != nil && dy != 0 {
			switch e.Get("deltaMode").Int() {
			case 1:
				dy /= 3
			case 2:
				dy = math.Copysign(1, dy)
			default:
				dy /= 100
			}
			h.opts.CtrlWheel(x, y, float32(-dy))
			h.requestFrame()
		}
		return nil
	}
	if math.Abs(dx) > math.Abs(dy) {
		switch e.Get("deltaMode").Int() {
		case 1:
			dx *= 20
		case 2:
			dx *= float64(h.ctx.Width())
		}
		h.emitPan(x, y, float32(dx), 0)
		return nil
	}
	if h.opts.Wheel == nil || dy == 0 {
		return nil
	}
	switch e.Get("deltaMode").Int() {
	case 1:
		dy /= 3
	case 2:
		// Preserve the existing wheel step for page units.
	default:
		dy /= 100
	}
	h.opts.Wheel(x, y, float32(-dy))
	h.requestFrame()
	return nil
}
