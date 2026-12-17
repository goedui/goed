package components

import (
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

// ScrollbarHoverChanged requests a paint only when a pointer crosses a scrollbar edge.
// Moving within a content region must not rebuild or repaint the whole workspace.
func ScrollbarHoverChanged(nodes []*runtime.VNode, fromX, fromY, toX, toY float32) bool {
	if fromX == toX && fromY == toY {
		return false
	}
	for _, n := range nodes {
		if n == nil || n.W <= 0 || n.H <= 0 {
			continue
		}
		if renderer.AttrBool(n, "overlayScrollbars") && scrollbarHoverMask(n, fromX, fromY) != scrollbarHoverMask(n, toX, toY) {
			return true
		}
		if ScrollbarHoverChanged(n.Children, fromX, fromY, toX, toY) {
			return true
		}
	}
	return false
}

func scrollbarHoverMask(n *runtime.VNode, x, y float32) uint8 {
	if x < n.X || x >= n.X+n.W || y < n.Y || y >= n.Y+n.H {
		return 0
	}
	var mask uint8
	if x >= n.X+n.W-scrollGutter(n) {
		mask |= 1
	}
	if y >= n.Y+n.H-scrollGutter(n) {
		mask |= 2
	}
	return mask
}
