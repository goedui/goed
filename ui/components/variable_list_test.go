package components

import (
	"fmt"
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
	"testing"
)

func TestVariableListBoundsConstructionAndPreservesAnchor(t *testing.T) {
	const id = "variable-history-test"
	ResetScroll(id)
	defer ResetScroll(id)
	heights := &VariableListHeights{}
	changed := false
	built := 0
	makeList := func() *runtime.VNode {
		return VirtualList(runtime.Props{ID: id, Style: runtime.Style{Width: 300, Height: 200}}, VirtualListOptions{
			Count: 10000, RowHeight: 30, Overscan: 2, Heights: heights,
			RenderItem: func(i int) *runtime.VNode {
				built++
				height := float32(30)
				if changed && i == 298 {
					height = 100
				}
				return runtime.H("vstack", runtime.Props{ID: fmt.Sprintf("row-%d", i), Style: runtime.Style{Height: height}}, runtime.Text(fmt.Sprint(i)))
			}})
	}
	ctx := &mockContext{w: 300, h: 200}
	n := makeList()
	renderer.PaintTree(ctx, []*runtime.VNode{n}, theme.Dark)
	if built > 15 {
		t.Fatalf("built %d rows before scrolling", built)
	}
	SetScrollOffset(id, 9000)
	n = makeList()
	renderer.PaintTree(ctx, []*runtime.VNode{n}, theme.Dark)
	row := runtime.FindByID([]*runtime.VNode{n}, "row-300")
	if row == nil {
		t.Fatal("visible row not constructed")
	}
	before := row.Y
	changed = true
	built = 0
	n = makeList()
	renderer.PaintTree(ctx, []*runtime.VNode{n}, theme.Dark)
	row = runtime.FindByID([]*runtime.VNode{n}, "row-300")
	if row == nil || row.Y != before {
		t.Fatalf("anchor moved after height correction: %v, before=%v", row, before)
	}
	if built > 15 || ScrollMaxOff(id, false) < 290000 {
		t.Fatalf("bad virtualization: built=%d max=%v", built, ScrollMaxOff(id, false))
	}
	ScrollToEnd(id)
	n = makeList()
	renderer.PaintTree(ctx, []*runtime.VNode{n}, theme.Dark)
	if runtime.FindByID([]*runtime.VNode{n}, "row-9999") == nil {
		t.Fatal("cannot reach end of history")
	}
}
