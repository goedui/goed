package components

import (
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestPanGestureKeepsNestedTargetAndStopsAtBoundary(t *testing.T) {
	for _, id := range []string{"pan-outer", "pan-inner"} {
		ResetScroll(id)
		t.Cleanup(func() { ResetScroll(id) })
	}
	inner := VStack(runtime.Props{ID: "pan-inner", Style: runtime.Style{Width: 200, Height: 100, OverflowY: runtime.OverflowAuto}},
		VStack(runtime.Props{Style: runtime.Style{Height: 600}}))
	outer := VStack(runtime.Props{ID: "pan-outer", Style: runtime.Style{Width: 300, Height: 200, OverflowY: runtime.OverflowAuto}},
		inner, VStack(runtime.Props{Style: runtime.Style{Height: 600}}))
	tree := []*runtime.VNode{outer}
	renderer.PaintTree(&mockContext{w: 300, h: 200}, tree, theme.Light)
	gesture := NewPanGesture(func() []*runtime.VNode { return tree }, 30, 30)
	if !gesture.Move(0, 80) || ScrollOffset("pan-inner") != 80 || ScrollOffset("pan-outer") != 0 {
		t.Fatal("gesture should start in the inner scroll container")
	}
	if !gesture.Contains(30, 30) || gesture.Contains(250, 150) {
		t.Fatal("gesture hit area should contain only its scroll container")
	}
	SetScrollOffset("pan-inner", ScrollMaxOff("pan-inner", false))
	if gesture.Move(0, 80) || ScrollOffset("pan-outer") != 0 {
		t.Fatal("momentum at the inner boundary must not move the parent")
	}
	// A new finger gesture at the boundary may intentionally move the parent.
	next := NewPanGesture(func() []*runtime.VNode { return tree }, 30, 30)
	if !next.Move(0, 30) || ScrollOffset("pan-outer") != 30 {
		t.Fatal("a new gesture should retain nested scroll chaining")
	}
	tree = nil
	if gesture.Move(0, -30) || gesture.Contains(30, 30) {
		t.Fatal("removed containers must stop receiving momentum")
	}
}

func TestPanGestureKeepsLogicalTargetAfterRerender(t *testing.T) {
	ResetScroll("pan-rebuilt")
	t.Cleanup(func() { ResetScroll("pan-rebuilt") })
	create := func() *runtime.VNode {
		return VStack(runtime.Props{ID: "pan-rebuilt", Style: runtime.Style{Width: 200, Height: 100, OverflowY: runtime.OverflowAuto}},
			VStack(runtime.Props{Style: runtime.Style{Height: 800}}))
	}
	tree := []*runtime.VNode{create()}
	paint := func() { renderer.PaintTree(&mockContext{w: 200, h: 100}, tree, theme.Light) }
	paint()
	gesture := NewPanGesture(func() []*runtime.VNode { return tree }, 30, 30)
	if !gesture.Move(0, 20) {
		t.Fatal("initial pan failed")
	}
	tree = []*runtime.VNode{create()}
	paint()
	if !gesture.Move(0, 20) || ScrollOffset("pan-rebuilt") != 40 {
		t.Fatal("rerendering the same list should preserve its gesture")
	}
}
