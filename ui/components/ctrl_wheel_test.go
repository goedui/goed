package components

import (
	"testing"

	"github.com/goedui/goed/ui/runtime"
)

func TestHandleCtrlWheelTargetsDeepestTopmostNode(t *testing.T) {
	var got string
	root := runtime.H("box", runtime.Props{OnCtrlWheel: func(float32) { got = "root" }})
	root.W, root.H = 100, 100
	behind := runtime.H("box", runtime.Props{OnCtrlWheel: func(float32) { got = "behind" }})
	behind.W, behind.H = 80, 80
	top := runtime.H("box", runtime.Props{})
	top.W, top.H = 50, 50
	child := runtime.H("box", runtime.Props{OnCtrlWheel: func(x, y, delta float32) bool {
		if x != 12 || y != 18 || delta != -2 {
			t.Fatalf("Ctrl+wheel event = %.0f, %.0f, %.0f", x, y, delta)
		}
		got = "child"
		return true
	}})
	child.W, child.H = 30, 30
	top.Children = []*runtime.VNode{child}
	root.Children = []*runtime.VNode{behind, top}

	if !HandleCtrlWheel([]*runtime.VNode{root}, 12, 18, -2) || got != "child" {
		t.Fatalf("handled = %v, dispatched = %q; want top child", got != "", got)
	}
}

func TestHandleCtrlWheelBubblesToParentAndIgnoresOutside(t *testing.T) {
	var got float32
	root := runtime.H("box", runtime.Props{OnCtrlWheel: func(delta float32) bool {
		got = delta
		return true
	}})
	root.W, root.H = 100, 100
	child := runtime.H("box", runtime.Props{OnCtrlWheel: func(float32) bool { return false }})
	child.W, child.H = 40, 40
	root.Children = []*runtime.VNode{child}

	if !HandleCtrlWheel([]*runtime.VNode{root}, 8, 8, 1) || got != 1 {
		t.Fatal("an unhandled child event should bubble to its parent")
	}
	got = 0
	if HandleCtrlWheel([]*runtime.VNode{root}, 120, 120, 1) || got != 0 {
		t.Fatal("an event outside the viewer should be ignored")
	}
}
