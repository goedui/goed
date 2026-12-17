//go:build linux

package linux

import "github.com/goedui/goed/ui/runtime"

type pointerCursor struct {
	x, y       float32
	inside     bool
	current    runtime.CursorShape
	link, text uintptr
}

func (h *host) syncCursor() {
	c := &h.cursor
	next := runtime.CursorArrow
	if c.inside {
		next = h.opts.Cursor.Resolve(c.x, c.y, h.opts.HandCursor)
	}
	if next == c.current || h.dpy == 0 || h.win == 0 {
		return
	}
	if next != runtime.CursorArrow {
		const xcHand2, xcXterm = 60, 152
		shape, id := &c.link, uintptr(xcHand2)
		if next == runtime.CursorText {
			shape, id = &c.text, xcXterm
		}
		if *shape == 0 {
			*shape = xc2(x.XCreateFontCursor, h.dpy, id)
		}
		if *shape == 0 {
			return
		}
		xc3(x.XDefineCursor, h.dpy, h.win, *shape)
	} else {
		xc2(x.XUndefineCursor, h.dpy, h.win)
	}
	c.current = next
	xc1(x.XFlush, h.dpy)
}

func (h *host) disposeCursor() {
	for _, shape := range []*uintptr{&h.cursor.link, &h.cursor.text} {
		if *shape != 0 && h.dpy != 0 {
			xc2(x.XFreeCursor, h.dpy, *shape)
			*shape = 0
		}
	}
}
