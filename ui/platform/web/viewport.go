//go:build js && wasm

package web

import (
	"fmt"
	"syscall/js"
)

type viewportLayout struct {
	window bool
	box    [4]float64
	input  [2]float64
	placed bool
}

func (h *host) setupViewport() {
	st := h.canvas.Get("style")
	st.Set("touchAction", "none")
	if css := js.Global().Get("CSS"); css.Truthy() && css.Call("supports", "touch-action", "pinch-zoom").Bool() {
		st.Set("touchAction", "pinch-zoom")
	}
	st.Set("userSelect", "none")
	st.Set("webkitUserSelect", "none")
	st.Set("webkitTouchCallout", "none")
	h.viewport.window = h.canvas.Call("getAttribute", "data-goed-viewport").String() == "window"
	if h.viewport.window {
		st.Set("position", "fixed")
	}
}

func (h *host) syncViewport() {
	if !h.viewport.window {
		return
	}
	win := js.Global()
	box := [4]float64{0, 0, win.Get("innerWidth").Float(), win.Get("innerHeight").Float()}
	if vv := win.Get("visualViewport"); vv.Truthy() {
		// Pinch zoom magnifies the existing app rather than laying it out again.
		if vv.Get("scale").Float() > 1.01 {
			return
		}
		box = [4]float64{vv.Get("offsetLeft").Float(), vv.Get("offsetTop").Float(), vv.Get("width").Float(), vv.Get("height").Float()}
	}
	if box == h.viewport.box || box[2] < 1 || box[3] < 1 {
		return
	}
	h.viewport.box = box
	st := h.canvas.Get("style")
	st.Set("left", fmt.Sprintf("calc(%gpx + env(safe-area-inset-left, 0px))", box[0]))
	st.Set("top", fmt.Sprintf("calc(%gpx + env(safe-area-inset-top, 0px))", box[1]))
	st.Set("width", fmt.Sprintf("calc(%gpx - env(safe-area-inset-left, 0px) - env(safe-area-inset-right, 0px))", box[2]))
	st.Set("height", fmt.Sprintf("calc(%gpx - env(safe-area-inset-top, 0px) - env(safe-area-inset-bottom, 0px))", box[3]))
}

func (h *host) positionInput(x, y float32) {
	if h.ctx.Width() <= 0 || h.ctx.Height() <= 0 {
		return
	}
	r := h.canvas.Call("getBoundingClientRect")
	x = min(max(x, 0), max(0, h.ctx.Width()-1))
	y = min(max(y, 0), max(0, h.ctx.Height()-1))
	position := [2]float64{
		r.Get("left").Float() + float64(x/h.ctx.Width())*r.Get("width").Float(),
		r.Get("top").Float() + float64(y/h.ctx.Height())*r.Get("height").Float(),
	}
	if h.viewport.placed && h.viewport.input == position {
		return
	}
	h.viewport.input, h.viewport.placed = position, true
	st := h.textarea.Get("style")
	st.Set("left", fmt.Sprintf("%gpx", position[0]))
	st.Set("top", fmt.Sprintf("%gpx", position[1]))
}
