//go:build js && wasm

package web

import (
	"syscall/js"

	"github.com/goedui/goed/ui/runtime"
)

func eventTime(event js.Value) float64 {
	if value := event.Get("timeStamp"); value.Type() == js.TypeNumber {
		return value.Float()
	}
	return js.Global().Get("performance").Call("now").Float()
}

func (h *host) stopMomentum() {
	h.momentum = kineticScroll{}
	h.momentumPan = runtime.PanGesture{}
}

func (h *host) movePan(pan runtime.PanGesture, x, y, dx, dy float32) bool {
	if pan.Move == nil {
		return h.emitPan(x, y, dx, dy)
	}
	if !pan.Move(dx, dy) {
		return false
	}
	h.requestFrame()
	return true
}

func (h *host) moveTouch(p *pointerGesture, x, y float32, time float64) {
	position := float64(p.startY - y)
	dx, dy := float32(0), p.lastY-y
	if p.axis == 'x' {
		position = float64(p.startX - x)
		dx, dy = p.lastX-x, 0
	}
	if dx != 0 || dy != 0 {
		if !h.movePan(p.pan, p.startX, p.startY, dx, dy) {
			p.velocity = velocityTracker{}
		}
		p.velocity.add(position, time)
	}
	p.lastX, p.lastY = x, y
}

func (h *host) startMomentum(p *pointerGesture, time float64) {
	h.momentumPan = p.pan
	h.momentum.start(p.startX, p.startY, p.axis == 'x', p.velocity.release(time), time)
	if h.momentum.active {
		h.requestFrame()
	}
}

func (h *host) advanceMomentum(time float64) {
	dx, dy := h.momentum.step(time)
	if (dx != 0 || dy != 0) && !h.movePan(h.momentumPan, h.momentum.x, h.momentum.y, dx, dy) {
		h.stopMomentum()
	}
	if h.momentum.active {
		h.requestFrame()
	}
}
