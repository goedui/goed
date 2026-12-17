package components

import (
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func overlayScrollFixture(t *testing.T) (*runtime.VNode, theme.Theme) {
	t.Helper()
	id := t.Name()
	n := Scroll(runtime.Props{ID: id, Style: runtime.Style{OverflowX: runtime.OverflowAuto}})
	n.X, n.Y, n.W, n.H = 10, 20, 200, 100
	scrollSetLayout(id, false, 0, scrollExtentEntry{maxOff: 900, view: 100, content: 1000, viewH: 100, contentH: 1000})
	scrollSetLayout(id, true, 0, scrollExtentEntry{maxOff: 400, view: 200, content: 600})
	th := theme.Dark
	th.OverlayScrollbars, th.ScrollbarWidth = true, 4
	th.Scrollbar = runtime.RGBA(255, 255, 255, 51)
	renderer.SetPointer(-1, -1, false)
	EndScrollDrag()
	t.Cleanup(func() {
		scrollDelOffset(id, false)
		scrollDelOffset(id, true)
		EndScrollDrag()
		renderer.SetPointer(-1, -1, false)
	})
	return n, th
}

func TestOverlayScrollbarEdgeAndAxisHover(t *testing.T) {
	n, th := overlayScrollFixture(t)
	ctx := &mockContext{}
	paintScrollbar(ctx, n, renderer.TextStyle{}, th)
	if len(ctx.rounds) != 2 {
		t.Fatalf("painted %d bars, want two", len(ctx.rounds))
	}
	vertical, horizontal := ctx.rounds[0], ctx.rounds[1]
	if vertical.w != 4 || vertical.x+vertical.w != n.X+n.W-2 || horizontal.h != 4 || horizontal.y+horizontal.h != n.Y+n.H-2 {
		t.Fatalf("bars must keep a 2 DIP outer gap: vertical=%+v horizontal=%+v", vertical, horizontal)
	}
	if vertical.h < 32 || horizontal.w < 32 {
		t.Fatal("overlay thumbs are too small to grab")
	}
	renderer.SetPointer(n.X+40, n.Y+40, false)
	if got := scrollbarColor(n, n.ID(), false, th); got != vertical.c {
		t.Fatal("hovering content changed the scrollbar")
	}
	renderer.SetPointer(n.X+n.W-3, n.Y+20, false)
	ctx = &mockContext{}
	paintScrollbar(ctx, n, renderer.TextStyle{}, th)
	if ctx.rounds[0].w != 6 || ctx.rounds[0].c.A <= vertical.c.A {
		t.Fatalf("vertical edge did not emphasize its thumb: %+v", ctx.rounds[0])
	}
	if ctx.rounds[1].h != horizontal.h || ctx.rounds[1].c != horizontal.c {
		t.Fatal("vertical hover also emphasized the horizontal scrollbar")
	}
}

func TestOverlayScrollbarDragReachesBothEndsAndLeavesCorner(t *testing.T) {
	n, th := overlayScrollFixture(t)
	paintScrollbar(&mockContext{}, n, renderer.TextStyle{}, th)
	barY, barH, _, _ := scrollBarGeom(n)
	renderer.SetPointer(n.X+n.W-3, barY+barH/2, true)
	beginScrollDrag(n)
	if !ScrollDragging() || scrollDragH {
		t.Fatal("vertical thumb did not capture the pointer")
	}
	renderer.SetPointer(n.X+n.W-3, n.Y+n.H+200, true)
	dragScroll(n)
	if got := ScrollOffset(n.ID()); got != 900 {
		t.Fatalf("vertical drag stopped at %v, want 900", got)
	}
	barY, barH, _, _ = scrollBarGeom(n)
	if barY+barH > n.Y+n.H-scrollGutter(n) {
		t.Fatal("vertical thumb overlaps the horizontal scrollbar corner")
	}
	EndScrollDrag()
	barX, barW, _, _ := scrollBarGeomH(n)
	renderer.SetPointer(barX+barW/2, n.Y+n.H-3, true)
	beginScrollDrag(n)
	if !ScrollDragging() || !scrollDragH {
		t.Fatal("horizontal thumb did not capture the pointer")
	}
	renderer.SetPointer(n.X+n.W+200, n.Y+n.H-3, true)
	dragScroll(n)
	if got := ScrollOffsetAxis(n.ID(), true); got != 400 {
		t.Fatalf("horizontal drag stopped at %v, want 400", got)
	}
	barX, barW, _, _ = scrollBarGeomH(n)
	if barX+barW > n.X+n.W-scrollGutter(n) {
		t.Fatal("horizontal thumb overlaps the vertical scrollbar corner")
	}
}

func TestOverlayScrollbarFollowsOverflowAndHiddenAxes(t *testing.T) {
	n, th := overlayScrollFixture(t)
	scrollSetLayout(n.ID(), false, 0, scrollExtentEntry{maxOff: 12, view: 100, content: 112, viewH: 100, contentH: 112})
	scrollSetLayout(n.ID(), true, 0, scrollExtentEntry{view: 200, content: 200})
	ctx := &mockContext{}
	paintScrollbar(ctx, n, renderer.TextStyle{}, th)
	if len(ctx.rounds) != 1 || !scrollbarPainted(n) {
		t.Fatal("a small real overflow must still have a draggable scrollbar")
	}
	renderer.SetPointer(n.X+n.W-3, ctx.rounds[0].y+5, true)
	beginScrollDrag(n)
	if !ScrollDragging() {
		t.Fatal("the painted thumb could not be grabbed")
	}
	EndScrollDrag()
	n.Style.OverflowY = runtime.OverflowHidden
	scrollSetLayout(n.ID(), true, 0, scrollExtentEntry{maxOff: 400, view: 200, content: 600})
	n.Attrs["noscrollbar"] = true
	ctx = &mockContext{}
	paintScrollbar(ctx, n, renderer.TextStyle{}, th)
	if len(ctx.rounds) != 0 {
		t.Fatal("a hidden scrollbar was painted")
	}
	renderer.SetPointer(n.X+20, n.Y+n.H-3, true)
	beginScrollDrag(n)
	if ScrollDragging() {
		t.Fatal("an invisible horizontal scrollbar intercepted the content")
	}
}

func TestOverlayScrollbarPolicyDoesNotChangeLegacyGeometry(t *testing.T) {
	n, th := overlayScrollFixture(t)
	th.OverlayScrollbars = false
	ctx := &mockContext{}
	paintScrollbar(ctx, n, renderer.TextStyle{}, th)
	if len(ctx.rounds) != 2 || ctx.rounds[0].w != 6 || ctx.rounds[0].x != n.X+n.W-10 || scrollGutter(n) != 18 {
		t.Fatalf("legacy geometry changed: %+v", ctx.rounds)
	}
}
