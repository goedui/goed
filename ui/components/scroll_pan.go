package components

import (
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

// NewPanGesture binds the first container that moves. Momentum cannot migrate
// to another container when content passes under the gesture's starting point.
func NewPanGesture(tree func() []*runtime.VNode, x, y float32) runtime.PanGesture {
	var target *runtime.VNode
	resolve := func() *runtime.VNode {
		if target == nil {
			return nil
		}
		if id := target.ID(); id != "" {
			return runtime.FindByID(tree(), id)
		}
		var found *runtime.VNode
		runtime.Walk(tree(), func(n *runtime.VNode) bool {
			if n == target {
				found = n
				return true
			}
			return false
		})
		return found
	}
	move := func(n *runtime.VNode, dx, dy float32) bool {
		if dy != 0 && (dispatchWheel(n, x, y, -dy/wheelScrollStep) || scrollWithWheelFixed(n, -dy/wheelScrollStep, false)) {
			return true
		}
		return dx != 0 && scrollWithWheelFixed(n, -dx/wheelScrollStep, true)
	}
	return runtime.PanGesture{
		Move: func(dx, dy float32) bool {
			if target != nil {
				return move(resolve(), dx, dy)
			}
			nodes := tree()
			if modal := topmostScrollOverlay(nodes, x, y); modal != nil {
				nodes = []*runtime.VNode{modal}
			}
			chain := wheelChain(nodes, x, y)
			for i := len(chain) - 1; i >= 0; i-- {
				if move(chain[i], dx, dy) {
					target = chain[i]
					return true
				}
			}
			return false
		},
		Contains: func(px, py float32) bool {
			n := resolve()
			return n != nil && renderer.Contains(n, px, py)
		},
	}
}
