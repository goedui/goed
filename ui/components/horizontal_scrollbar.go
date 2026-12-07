package components

import (
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func init() {
	renderer.Register("horizontal-scrollbar", renderer.Widget{
		Measure: func(_ renderer.Context, n *runtime.VNode, w, _ float32, _ renderer.TextStyle, _ theme.Theme) (float32, float32) {
			if n.Style.Width > 0 {
				w = n.Style.Width
			}
			return w, 17
		},
		Paint: paintHorizontalScrollbar,
	})
}

var horizontalGrab struct {
	id string
	x  float32
}

// HorizontalScrollbar is a classic scrollbar bound to an overflow container's ID in Anchor.
// Keep the container's horizontal overflow enabled; noscrollbar hides its overlay thumb.
func HorizontalScrollbar(p runtime.Props) *runtime.VNode {
	n := runtime.H("horizontal-scrollbar", p)
	n.Style.Height, n.Style.MinHeight = 17, 17
	n.OnClick = func() {}
	n.Attrs["scrollDrag"] = true
	n.Attrs["onPointerDown"] = func() { beginHorizontalScrollbar(n) }
	n.Attrs["onPointerDrag"] = func() { dragHorizontalScrollbar(n) }
	n.Attrs["onPointerUp"] = func() { horizontalGrab.id = "" }
	return n
}

func horizontalScrollbarGeometry(n *runtime.VNode) (id string, x, width, track, maximum float32) {
	id = renderer.AttrString(n, "anchor")
	scrollMu.RLock()
	entry := scrollExtent[scrollKey(id, true)]
	offset := scrollOffset[scrollKey(id, true)]
	scrollMu.RUnlock()
	track = max(0, n.W-34)
	width = track
	maximum = entry.maxOff
	if entry.content > 0 && maximum > 0 {
		width = min(track, max(20, track*entry.view/entry.content))
	}
	x = n.X + 17
	if maximum > 0 {
		x += (track - width) * min(1, max(0, offset/maximum))
	}
	return
}

func paintHorizontalScrollbar(ctx renderer.Context, n *runtime.VNode, _ renderer.TextStyle, _ theme.Theme) {
	_, x, width, _, maximum := horizontalScrollbarGeometry(n)
	ctx.FillRect(n.X, n.Y, n.W, n.H, renderer.RGB(240, 240, 240))
	color := renderer.RGB(100, 100, 100)
	if maximum <= 0 {
		color = renderer.RGB(180, 180, 180)
	}
	for _, end := range []bool{false, true} {
		cx, direction := n.X+8, float32(-1)
		if end {
			cx, direction = n.X+n.W-8, 1
		}
		cy := n.Y + n.H/2
		ctx.DrawLine(cx-direction*2, cy-3, cx+direction, cy, color, 1.2)
		ctx.DrawLine(cx+direction, cy, cx-direction*2, cy+3, color, 1.2)
	}
	if width > 0 && maximum > 0 {
		ctx.FillRect(x, n.Y+1, width, n.H-2, renderer.RGB(204, 204, 204))
	}
}

func setHorizontalScrollbar(n *runtime.VNode, value float32) {
	id, _, _, _, maximum := horizontalScrollbarGeometry(n)
	scrollSetOffset(id, true, min(maximum, max(0, value)))
	if callback, ok := n.Attrs["onScroll"].(func(float32)); ok {
		callback(scrollGetOffset(id, true))
	}
}

func beginHorizontalScrollbar(n *runtime.VNode) {
	horizontalGrab.id = ""
	px, _, ok := renderer.Pointer()
	if !ok {
		return
	}
	id, x, width, _, maximum := horizontalScrollbarGeometry(n)
	if maximum <= 0 {
		return
	}
	offset := scrollGetOffset(id, true)
	switch {
	case px < n.X+17:
		setHorizontalScrollbar(n, offset-40)
	case px > n.X+n.W-17:
		setHorizontalScrollbar(n, offset+40)
	case px >= x && px <= x+width:
		horizontalGrab.id, horizontalGrab.x = id, px-x
	default:
		scrollMu.RLock()
		page := scrollExtent[scrollKey(id, true)].view
		scrollMu.RUnlock()
		if px < x {
			page = -page
		}
		setHorizontalScrollbar(n, offset+page)
	}
}

func dragHorizontalScrollbar(n *runtime.VNode) {
	px, _, ok := renderer.Pointer()
	id, _, width, track, maximum := horizontalScrollbarGeometry(n)
	if !ok || horizontalGrab.id != id || track <= width {
		return
	}
	setHorizontalScrollbar(n, (px-n.X-17-horizontalGrab.x)*maximum/(track-width))
}
