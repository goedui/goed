package components

import (
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestOverlaySurfaceIndependentOfWhiteTitlebar(t *testing.T) {
	t.Cleanup(func() { renderer.SetPointer(-1, -1, false) })
	for _, dark := range []bool{false, true} {
		th := theme.Light
		if dark {
			th = theme.Dark
		}
		th.Titlebar = runtime.RGB(255, 255, 255)
		th.Surface = runtime.RGB(245, 245, 245)
		th.SurfaceHover = runtime.RGB(226, 235, 244)
		if dark {
			th.Surface = runtime.RGB(54, 54, 54)
			th.SurfaceHover = runtime.RGB(88, 88, 88)
		}
		dialog := Dialog(runtime.Props{Title: "Save changes"}, runtime.Text("Body"))
		renderer.PaintTree(dialogCtx(), []*runtime.VNode{dialog}, th)
		if len(dialog.Children) != 1 || dialog.Children[0].Style.Background != th.Surface {
			t.Fatalf("dialog uses titlebar color for dark=%v", dark)
		}

		popover := Popover(runtime.Props{Items: []string{"First", "Second"}})
		renderer.SetPointer(-1, -1, false)
		renderer.PaintTree(dialogCtx(), []*runtime.VNode{popover}, th)
		row := popover.Children[0]
		renderer.SetPointer(row.X+row.W/2, row.Y+row.H/2, false)
		ctx := dialogCtx()
		paintPopover(ctx, popover, renderer.TextStyle{FontSize: 12}, th)
		foundHover, foundSurface := false, false
		for _, fill := range append(ctx.fills, ctx.rounds...) {
			if fill.x == row.X && fill.y == row.Y && fill.w == row.W && fill.h == row.H {
				foundHover = fill.c == renderer.ColorFrom(th.SurfaceHover)
			}
			if fill.c == renderer.ColorFrom(th.Surface) {
				foundSurface = true
			}
		}
		if !foundHover || !foundSurface {
			t.Fatalf("menu surface=%v, hover=%v for dark=%v", foundSurface, foundHover, dark)
		}
	}
}
