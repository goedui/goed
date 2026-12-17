package components

import (
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestDrawerDockingSurvivesRelayoutAndResize(t *testing.T) {
	for _, align := range []string{"", "end", "right"} {
		t.Run("align="+align, func(t *testing.T) {
			body := VStack(runtime.Props{ID: "drawer-body", Style: runtime.Style{Flex: 1}})
			n := Drawer(runtime.Props{AlignX: align, Style: runtime.Style{Position: runtime.PositionAbsolute, Inset: runtime.InsetAll}}, body)
			n.Attrs["width"] = float32(620)
			ctx := dialogCtx()
			for _, size := range [][2]float32{{1000, 800}, {1000, 800}, {500, 600}, {1200, 900}} {
				ctx.w, ctx.h = size[0], size[1]
				renderer.PaintTree(ctx, []*runtime.VNode{n}, theme.Dark)
				panel := n.Children[0]
				wantW := min(float32(620), n.W-32)
				wantX := n.X
				if align != "" {
					wantX += n.W - wantW
				}
				if panel.X != wantX || panel.Y != n.Y || panel.W != wantW || panel.H != n.H {
					t.Fatalf("viewport=%v panel=(%v,%v,%v,%v), want=(%v,%v,%v,%v)", size, panel.X, panel.Y, panel.W, panel.H, wantX, n.Y, wantW, n.H)
				}
				if len(panel.Children) != 1 || panel.Children[0] != body || body.W != panel.W || body.H != panel.H {
					t.Fatal("relayout must preserve the original content and stretch it to the panel")
				}
			}
		})
	}
}

func TestDrawerBlocksUnderlyingClicksAndDismissesOutside(t *testing.T) {
	for _, modal := range []bool{false, true} {
		closes, underlying := 0, 0
		base := Box(runtime.Props{Style: runtime.Style{Flex: 1}, OnClick: func() { underlying++ }})
		n := Drawer(runtime.Props{AlignX: "end", Modal: modal, OnClose: func() { closes++ }, Style: runtime.Style{Position: runtime.PositionAbsolute, Inset: runtime.InsetAll}}, VStack(runtime.Props{Style: runtime.Style{Flex: 1}}))
		n.Attrs["width"] = float32(620)
		nodes := []*runtime.VNode{base, n}
		renderer.PaintTree(dialogCtx(), nodes, theme.Dark)
		click := func(x, y float32) {
			t.Helper()
			hits := runtime.CollectHits(nodes)
			for i := len(hits) - 1; i >= 0; i-- {
				if hits[i].Contains(x, y) && hits[i].OnClick != nil {
					hits[i].OnClick()
					return
				}
			}
			t.Fatal("no click target")
		}
		panel := n.Children[0]
		click(panel.X+10, panel.Y+10)
		if closes != 0 || underlying != 0 {
			t.Fatal("click inside drawer escaped the panel")
		}
		click(n.X+10, n.Y+10)
		wantClose := 1
		if modal {
			wantClose = 0
		}
		if closes != wantClose || underlying != 0 {
			t.Fatalf("modal=%v outside click: closes=%d underlying=%d", modal, closes, underlying)
		}
		if !runtime.DispatchKey(nodes, runtime.KeyEvent{Key: runtime.KeyEscape, Down: true}) || closes != wantClose+1 {
			t.Fatal("Escape must close and consume the key")
		}
	}
}
