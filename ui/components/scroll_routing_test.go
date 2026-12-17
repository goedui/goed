package components

import (
	"testing"
	"time"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestWheelPrioritizesPaintedFloatingPanel(t *testing.T) {
	for _, smooth := range []bool{false, true} {
		for _, id := range []string{"wheel-background", "wheel-floating"} {
			ResetScroll(id)
			t.Cleanup(func() { ResetScroll(id) })
		}
		background := Scroll(runtime.Props{ID: "wheel-background", Style: runtime.Style{Flex: 1}},
			VStack(runtime.Props{Style: runtime.Style{Height: 1500}}))
		floating := Scroll(runtime.Props{ID: "wheel-floating", Style: runtime.Style{Position: runtime.PositionAbsolute,
			Left: 20, Top: 20, Width: 150, Height: 100}}, VStack(runtime.Props{Style: runtime.Style{Height: 500}}))
		// Absolute siblings paint last even when they appear first in the tree.
		nodes := []*runtime.VNode{runtime.H("layer", runtime.Props{Style: runtime.Style{Flex: 1}}, floating, background)}
		renderer.PaintTree(&mockContext{w: 400, h: 300}, nodes, theme.Dark)
		now := time.Unix(1000, 0)
		if smooth {
			var s WheelSmoother
			s.Handle(nodes, floating.X+20, floating.Y+20, -1, now)
			s.Advance(nodes, now.Add(time.Second))
		} else {
			HandleWheel(nodes, floating.X+20, floating.Y+20, -1)
		}
		if ScrollOffset("wheel-floating") != wheelScrollStep || ScrollOffset("wheel-background") != 0 {
			t.Fatalf("smooth=%v: wheel reached the wrong painted layer (got %.1f)", smooth, ScrollOffset("wheel-floating"))
		}
	}
}

func TestWheelPopoverBlocksBackground(t *testing.T) {
	nodes := smoothTestList(t, "wheel-popover-background")
	paintSmoothTest(nodes)
	popover := runtime.H("popover")
	popover.X, popover.Y, popover.W, popover.H = 0, 0, 100, 100
	nodes = append(nodes, popover)
	HandleWheel(nodes, 30, 30, -2)
	var s WheelSmoother
	s.Handle(nodes, 30, 30, -2, time.Now())
	if ScrollOffset("wheel-popover-background") != 0 || s.Active() {
		t.Fatal("popover allowed background scrolling")
	}
}

func TestSmoothWheelStopsWhenModalOpensOrContentShrinks(t *testing.T) {
	nodes := smoothTestList(t, "smooth-interrupted")
	paintSmoothTest(nodes)
	now := time.Unix(1000, 0)
	var s WheelSmoother
	s.Handle(nodes, 30, 30, -8, now)
	s.Advance(nodes, now.Add(16*time.Millisecond))
	before := ScrollOffset("smooth-interrupted")
	modal := runtime.H("dialog")
	modal.X, modal.Y, modal.W, modal.H = 0, 0, 300, 100
	if s.Advance(append(nodes, modal), now.Add(32*time.Millisecond)) || s.Active() || ScrollOffset("smooth-interrupted") != before {
		t.Fatal("opening a modal did not stop background motion")
	}
	s.Handle(nodes, 30, 30, -8, now)
	scrollSetLayout("smooth-interrupted", false, before, scrollExtentEntry{maxOff: 10, viewH: 100, contentH: 110})
	s.Advance(nodes, now.Add(16*time.Millisecond))
	if got := ScrollOffset("smooth-interrupted"); got > 10 || s.Active() {
		t.Fatalf("shrinking content overshot its new boundary: %v", got)
	}
}

func TestSmoothWheelHorizontalStripKeepsVerticalOffset(t *testing.T) {
	const id = "smooth-horizontal"
	ResetScroll(id)
	t.Cleanup(func() { ResetScroll(id) })
	n := HStack(runtime.Props{ID: id, Style: runtime.Style{Flex: 1, Height: 40,
		OverflowX: runtime.OverflowAuto, OverflowY: runtime.OverflowHidden}},
		Box(runtime.Props{Style: runtime.Style{Width: 800, Height: 40}}))
	nodes := []*runtime.VNode{n}
	paintSmoothTest(nodes)
	now := time.Unix(1000, 0)
	var s WheelSmoother
	if !s.Handle(nodes, n.X+20, n.Y+20, -2, now) {
		t.Fatal("horizontal strip did not accept the wheel")
	}
	finishWheel(&s, nodes, now)
	if ScrollOffsetAxis(id, true) != 2*wheelScrollStep || ScrollOffset(id) != 0 {
		t.Fatalf("horizontal strip moved the wrong axis: got %.1f want %.1f", ScrollOffsetAxis(id, true), 2*wheelScrollStep)
	}
}
