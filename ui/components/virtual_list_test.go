package components

import (
	"fmt"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestVirtualListKeepsFullScrollRangeAndBuildsVisibleRows(t *testing.T) {
	const id = "virtual-list-test"
	ResetScroll(id)
	t.Cleanup(func() { ResetScroll(id) })
	n := VirtualList(runtime.Props{ID: id, Style: runtime.Style{Width: 220, Height: 120}}, VirtualListOptions{
		Count: 1000, RowHeight: 20, Overscan: 2,
		RenderItem: func(index int) *runtime.VNode {
			return runtime.H("hstack", runtime.Props{ID: fmt.Sprintf("virtual-row-%d", index), Style: runtime.Style{Height: 20}}, runtime.Text(fmt.Sprint(index)))
		},
	})
	ctx := &mockContext{w: 300, h: 180}
	paint := func() { renderer.PaintTree(ctx, []*runtime.VNode{n}, theme.Dark) }
	paint()
	if got := len(n.Children); got > 12 {
		t.Fatalf("initial viewport built %d rows", got)
	}
	if runtime.FindByID([]*runtime.VNode{n}, "virtual-row-999") != nil {
		t.Fatal("offscreen row was built before scrolling")
	}
	if got, want := ContentHeight(n), float32(20000); got != want {
		t.Fatalf("content height = %.0f, want %.0f", got, want)
	}
	SetScrollOffset(id, 10000)
	paint()
	if runtime.FindByID([]*runtime.VNode{n}, "virtual-row-500") == nil {
		t.Fatal("scrolling did not build the row at the new offset")
	}
	if got := len(n.Children); got > 12 {
		t.Fatalf("scrolled viewport built %d rows", got)
	}
	if ScrollMaxOff(id, false) < 19800 {
		t.Fatalf("virtual list lost its scroll extent: %.0f", ScrollMaxOff(id, false))
	}
}
