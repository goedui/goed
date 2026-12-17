package components

import (
	"math"
	"time"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

// WheelSmoother animates native scroll offsets on the UI thread. Custom wheel
// handlers keep their immediate semantics (terminal input, completion lists).
type WheelSmoother struct {
	viewport  wheelViewport
	position  float32
	goal      float32
	direction float32
	last      time.Time
	accel     wheelAccelTracker
}

type wheelViewport struct {
	node       *runtime.VNode
	horizontal bool
	editor     *editState
}

func nativeWheelViewport(n *runtime.VNode) wheelViewport {
	if n == nil {
		return wheelViewport{}
	}
	if area, ok := n.Attrs["wheelTarget"].(*runtime.VNode); ok {
		n = area
	}
	if n == nil || n.ID() == "" || n.W <= 0 || n.H <= 0 {
		return wheelViewport{}
	}
	if renderer.AttrBool(n, "nativeWheel") {
		if st := textareaState(n.ID()); st != nil {
			return wheelViewport{node: n, editor: st}
		}
		return wheelViewport{}
	}
	if n.Attrs["onWheel"] != nil || !scrollableNode(n) {
		return wheelViewport{}
	}
	horizontal := !runtime.OverflowScrolls(n.Style, false) && runtime.OverflowScrolls(n.Style, true)
	if horizontal && (n.Tag == "scroll" || renderer.AttrBool(n, "noWheelX")) ||
		!horizontal && !runtime.OverflowScrolls(n.Style, false) {
		return wheelViewport{}
	}
	return wheelViewport{node: n, horizontal: horizontal}
}

func (v wheelViewport) offset() float32 {
	if v.editor != nil {
		return v.editor.scrollY
	}
	return scrollGetOffset(v.node.ID(), v.horizontal)
}

func (v wheelViewport) limit() float32 {
	if v.editor != nil {
		if v.editor.layout == nil {
			return 0
		}
		lay := v.editor.layout
		return max(float32(0), float32(lay.maxLine+1)*lay.lineH+2*inputTopPad-v.node.H)
	}
	return wheelScrollLimit(v.node, v.horizontal)
}

func (v wheelViewport) set(offset float32) {
	if v.editor != nil {
		before := v.editor.scrollY
		v.editor.scrollY = offset
		v.editor.viewH = v.node.H
		v.editor.scrollSync = false
		if v.editor.scrollY != before {
			notifyScroll(v.node, v.editor)
		}
		return
	}
	before := scrollGetOffset(v.node.ID(), v.horizontal)
	scrollSetOffset(v.node.ID(), v.horizontal, offset)
	if after := scrollGetOffset(v.node.ID(), v.horizontal); after != before {
		if fn := onFloat(v.node, "onScroll"); fn != nil {
			fn(after)
		}
	}
}

func (v wheelViewport) same(other wheelViewport) bool {
	return v.node != nil && other.node != nil && v.node.ID() == other.node.ID() &&
		v.node.Tag == other.node.Tag && v.horizontal == other.horizontal && v.editor == other.editor
}

// Handle accumulates wheel distance without moving focus or rebuilding the tree.
func (s *WheelSmoother) Handle(nodes []*runtime.VNode, x, y, delta float32, now time.Time) bool {
	if delta == 0 || math.IsNaN(float64(delta)) || math.IsInf(float64(delta), 0) {
		return false
	}
	if modal := topmostScrollOverlay(nodes, x, y); modal != nil {
		nodes = []*runtime.VNode{modal}
	}
	chain := wheelChain(nodes, x, y)
	for i := len(chain) - 1; i >= 0; i-- {
		n := chain[i]
		v := nativeWheelViewport(n)
		if v.node != nil {
			current, limit := v.offset(), v.limit()
			if s.viewport.same(v) && current == s.position && s.direction*delta < 0 && s.goal != current &&
				(delta > 0 && current <= 0 || delta < 0 && current >= limit) {
				s.Cancel()
				return true
			}
			if delta < 0 && current < limit || delta > 0 && current > 0 {
				base, unit := current, wheelScrollStep
				if v.editor != nil {
					unit = wheelEditorStep
					v.editor.scrollSync = false
				}
				if s.viewport.same(v) && current == s.position && s.direction*delta > 0 {
					base = s.goal
				} else {
					s.last = now
				}
				mult := s.accel.multiplier(v.node.ID(), v.horizontal, delta, now)
				s.viewport, s.position = v, current
				s.goal = max(float32(0), min(limit, base-delta*unit*mult))
				s.direction = delta
				return true
			}
		} else if dispatchWheel(n, x, y, delta) || wheelScroll(n, delta) {
			s.Cancel()
			return true
		}
	}
	s.Cancel()
	return false
}

// Advance resolves the current node by ID, so rerenders retain motion but hidden
// panes and externally changed offsets cannot keep receiving stale animation.
func (s *WheelSmoother) Advance(nodes []*runtime.VNode, now time.Time) bool {
	if !s.Active() {
		return false
	}
	n := runtime.FindByID(nodes, s.viewport.node.ID())
	v := wheelViewport{}
	if n != nil {
		v = nativeWheelViewport(n)
	}
	if !s.viewport.same(v) || v.offset() != s.position || v.editor != nil && v.editor.scrollSync {
		s.Cancel()
		return false
	}
	// A newly opened modal blocks animations in the content behind it.
	if overlay := topmostScrollOverlay(nodes, n.X+n.W/2, n.Y+n.H/2); overlay != nil &&
		runtime.FindByID([]*runtime.VNode{overlay}, n.ID()) != n {
		s.Cancel()
		return false
	}
	dt := now.Sub(s.last).Seconds()
	if dt <= 0 {
		return false
	}
	s.last = now
	s.viewport = v
	s.goal = max(float32(0), min(v.limit(), s.goal))
	before := s.position
	// Exponential decay gives the same travel at different frame rates.
	s.position += (s.goal - s.position) * float32(-math.Expm1(-dt/0.042))
	s.position = max(float32(0), min(v.limit(), s.position))
	if math.Abs(float64(s.goal-s.position)) < 0.25 {
		s.position = s.goal
	}
	v.set(s.position)
	moved := s.position != before
	if s.position == s.goal {
		s.Cancel()
	}
	return moved
}

func (s *WheelSmoother) Active() bool { return s.viewport.node != nil }

// Surface returns an opaque viewport that can be repainted independently.
func (s *WheelSmoother) Surface() *runtime.VNode {
	n := s.viewport.node
	if n == nil {
		return nil
	}
	if block, ok := n.Attrs["scrollSurface"].(*runtime.VNode); ok {
		return block
	}
	if n.Attrs["scrollSurface"] == true {
		return n
	}
	return nil
}

// Cancel stops at the displayed position, allowing direct input to take over.
func (s *WheelSmoother) Cancel() { *s = WheelSmoother{} }
