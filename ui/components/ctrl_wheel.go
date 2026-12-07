package components

import (
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

// HandleCtrlWheel dispatches the platform's Ctrl+wheel event to the topmost
// node under the pointer. It is separate from HandleWheel so Ctrl never scrolls
// a document by accident.
func HandleCtrlWheel(nodes []*runtime.VNode, x, y, delta float32) bool {
	chain := ctrlWheelChain(nodes, x, y)
	for index := len(chain) - 1; index >= 0; index-- {
		n := chain[index]
		if n.Attrs != nil && dispatchCtrlWheel(n.Attrs["onCtrlWheel"], x, y, delta) {
			return true
		}
	}
	return false
}

func ctrlWheelChain(nodes []*runtime.VNode, x, y float32) []*runtime.VNode {
	for index := len(nodes) - 1; index >= 0; index-- {
		n := nodes[index]
		if n == nil || n.W <= 0 || n.H <= 0 || !renderer.Contains(n, x, y) {
			continue
		}
		children := ctrlWheelChain(n.Children, x, y)
		if len(children) > 0 {
			return append([]*runtime.VNode{n}, children...)
		}
		if n.Attrs != nil {
			if _, ok := n.Attrs["onCtrlWheel"]; ok {
				return []*runtime.VNode{n}
			}
		}
	}
	return nil
}

func dispatchCtrlWheel(handler any, x, y, delta float32) bool {
	switch fn := handler.(type) {
	case func(float32) bool:
		return fn(delta)
	case func(float32, float32, float32) bool:
		return fn(x, y, delta)
	case func(float32):
		fn(delta)
		return true
	case func(float32, float32, float32):
		fn(x, y, delta)
		return true
	default:
		return false
	}
}
