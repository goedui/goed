//go:build windows

package windows

import (
	"strings"
	"syscall"
	"unsafe"

	"github.com/goedui/goed/ui/renderer"
)

const maxDrawLayouts = 2048

type drawLayoutKey struct {
	text  string
	style renderer.TextStyle
	w, h  float32
}

type textLayouts struct {
	entries map[drawLayoutKey]com
	order   []drawLayoutKey
	next    int
}

func (l *textLayouts) draw(c *d2dContext, format com, text string, x, y, w, h float32, style renderer.TextStyle) bool {
	if len(text) > 192 || c.dwrite == 0 || unsafe.Sizeof(uintptr(0)) != 8 {
		return false
	}
	style.Color = renderer.Color{}
	key := drawLayoutKey{text, style, w, h}
	layout := l.entries[key]
	if layout == 0 {
		buf, n := utf16Buf(text)
		if n == 0 {
			return false
		}
		var err error
		layout, err = createTextLayout(c.dwrite, &buf[0], n, format, w, h)
		if err != nil {
			return false
		}
		// A token may be a slice of an entire editor document.
		key.text = strings.Clone(text)
		if l.entries == nil {
			l.entries = make(map[drawLayoutKey]com)
		}
		if len(l.order) < maxDrawLayouts {
			l.order = append(l.order, key)
		} else {
			old := l.order[l.next]
			release(l.entries[old])
			delete(l.entries, old)
			l.order[l.next] = key
			l.next = (l.next + 1) % maxDrawLayouts
		}
		l.entries[key] = layout
	}
	const idxDrawTextLayout = 28
	options := c.textOptions | d2dDrawTextClip
	if style.ViewportClipped {
		options &^= d2dDrawTextClip
	}
	syscall.SyscallN(c.rt.slot(idxDrawTextLayout), uintptr(c.rt), packPoint(d2d1Point2F{x, y}), uintptr(layout), uintptr(c.brush), options)
	return true
}

func (l *textLayouts) clear() {
	for _, layout := range l.entries {
		release(layout)
	}
	*l = textLayouts{}
}
