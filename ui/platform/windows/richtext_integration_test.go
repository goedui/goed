//go:build windows

package windows_test

import (
	"testing"

	"github.com/goedui/goed/ui/components"
	"github.com/goedui/goed/ui/platform/windows"
	"github.com/goedui/goed/ui/renderer"
	uiruntime "github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestNativeRichTextMixedBoldMatchesDirectWriteWidth(t *testing.T) {
	const line = "DWM 边框失败缓存 + GDI 区域差集手绘 1px 轮廓"
	th := theme.Dark
	th.FontFamily = "Segoe UI, Microsoft YaHei UI"
	th.FontSize = 13

	var post func(func())
	var closeWindow func()
	var ran bool
	err := windows.Run(windows.Options{
		Title: "goed-richtext-width-test", Width: 640, Height: 160, NoWindowBorder: true,
		BindPost:    func(fn func(func())) { post = fn },
		CloseWindow: func(fn func()) { closeWindow = fn },
		Paint: func(ctx renderer.Context) {
			if ran {
				return
			}
			ran = true
			defer func() { post(closeWindow) }()

			md := components.Markdown(uiruntime.Props{
				Style: uiruntime.Style{Width: 600, FontSize: 13},
			}, "7. **"+line+"**")
			renderer.PaintTree(ctx, []*uiruntime.VNode{md}, th)

			var rich *uiruntime.VNode
			uiruntime.Walk([]*uiruntime.VNode{md}, func(n *uiruntime.VNode) bool {
				if n.Tag == "richtext" && n.Text == line {
					rich = n
					return true
				}
				return false
			})
			if rich == nil {
				t.Fatal("markdown list item richtext node not found")
			}
			wantW, _ := ctx.MeasureText(line, 100000, renderer.TextStyle{
				FontFamily: th.FontFamily, FontSize: 13, Weight: 700, NoWrap: true,
			})
			rec := &drawWidthRecorder{Context: ctx}
			renderer.PaintTree(rec, []*uiruntime.VNode{md}, th)
			found := false
			for _, draw := range rec.draws {
				if draw.text == line {
					found = true
					if draw.w < wantW {
						t.Errorf("DrawText width %.2f < DirectWrite width %.2f for %q (right glyph clipped by %.2fpx)",
							draw.w, wantW, line, wantW-draw.w)
					}
				}
			}
			if !found {
				t.Errorf("merged line %q was not drawn", line)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !ran {
		t.Fatal("native paint test did not execute")
	}
}

type drawWidthRecorder struct {
	renderer.Context
	draws []struct {
		text string
		w    float32
	}
}

func (r *drawWidthRecorder) DrawText(text string, x, y, maxW, maxH float32, style renderer.TextStyle) {
	r.draws = append(r.draws, struct {
		text string
		w    float32
	}{text: text, w: maxW})
	r.Context.DrawText(text, x, y, maxW, maxH, style)
}
