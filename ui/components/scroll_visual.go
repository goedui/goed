package components

import (
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

// Hover belongs to one edge, so moving over content does not light up both bars.
func scrollbarHovered(n *runtime.VNode, horizontal bool) bool {
	if n == nil {
		return false
	}
	x, y, ok := renderer.Pointer()
	if !ok || x < n.X || x >= n.X+n.W || y < n.Y || y >= n.Y+n.H {
		return false
	}
	if horizontal {
		return y >= n.Y+n.H-scrollGutter(n)
	}
	return x >= n.X+n.W-scrollGutter(n)
}

func scrollbarColor(n *runtime.VNode, id string, horizontal bool, th theme.Theme) renderer.Color {
	bar := renderer.ColorFrom(th.Scrollbar)
	if color, ok := n.Attrs["scrollbarColor"].(runtime.Color); ok && color.A > 0 {
		bar = renderer.ColorFrom(color)
	}
	if bar.A == 0 {
		bar = renderer.ColorFrom(th.Foreground)
		bar.A = 0.18
	}
	dragging := id != "" && scrollDragID == id && scrollDragH == horizontal
	if th.OverlayScrollbars {
		if scrollbarHovered(n, horizontal) {
			alpha := float32(.35)
			if !th.Dark {
				alpha = .50
			}
			bar.A = max(bar.A, alpha)
		}
		if dragging {
			bar.A = max(bar.A, .60)
		}
	} else if dragging {
		bar.A = max(bar.A, .62)
	}
	return bar
}

func scrollbarThickness(n *runtime.VNode, th theme.Theme, horizontal bool) (width, inset float32) {
	width, configured := n.Attrs["scrollbarWidth"].(float32)
	if !configured || width <= 0 {
		width = 6
		if renderer.AttrBool(n, "widebar") {
			width = 8
		} else if th.OverlayScrollbars {
			width = th.ScrollbarWidth
			if width <= 0 {
				width = 4
			}
		}
	}
	if th.OverlayScrollbars {
		if scrollbarHovered(n, horizontal) || scrollID(n) != "" && scrollDragID == scrollID(n) && scrollDragH == horizontal {
			width = max(width, 6)
		}
		// Paint and hit testing share a transparent gutter; the outer gap stays 2 DIP.
		return width, width + 2
	}
	if renderer.AttrBool(n, "widebar") && !configured {
		return width, 18
	}
	return width, max(width+2, 10)
}
