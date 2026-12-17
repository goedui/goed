//go:build js && wasm

package web

import "github.com/goedui/goed/ui/runtime"

type pointerCursor struct {
	x, y            float32
	inside, applied bool
	current         runtime.CursorShape
}

func (h *host) syncCursor() {
	c := &h.cursor
	next := runtime.CursorArrow
	if c.inside {
		next = h.opts.Cursor.Resolve(c.x, c.y, h.opts.HandCursor)
	}
	if c.applied && next == c.current {
		return
	}
	shape := "default"
	switch next {
	case runtime.CursorHand:
		shape = "pointer"
	case runtime.CursorText:
		shape = "text"
	}
	h.canvas.Get("style").Set("cursor", shape)
	c.current, c.applied = next, true
}
