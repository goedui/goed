package components

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

type stackWrapContext struct{ mockContext }

func (c *stackWrapContext) MeasureText(text string, limit float32, style renderer.TextStyle) (float32, float32) {
	w := float32(len([]rune(text))) * style.FontSize * 0.5
	lines := float32(1)
	if !style.NoWrap && limit > 0 && w > limit {
		lines = float32(math.Ceil(float64(w / limit)))
		w = limit
	}
	return w, lines * style.FontSize * 1.25
}

func TestStackMaxWidthMeasuresWrappedHeight(t *testing.T) {
	for _, tag := range []string{"vstack", "hstack"} {
		t.Run(tag, func(t *testing.T) {
			body := runtime.Text(runtime.Props{Style: runtime.Style{Flex: 1, FontSize: 13}}, strings.Repeat("x", 100))
			box := runtime.H(tag, runtime.Props{Style: runtime.Style{MaxWidth: 200, Padding: 10}}, body)
			ctx := &stackWrapContext{mockContext: mockContext{w: 400, h: 600}}
			style := renderer.TextStyle{FontSize: 13}
			_, textH := ctx.MeasureText(body.Text, 180, style)
			if w, h := renderer.MeasureNode(ctx, box, 0, 0, style, theme.Light); w != 200 || h != textH+20 {
				t.Fatalf("unconstrained measure = (%g,%g), want (200,%g)", w, h, textH+20)
			}
			root := VStack(runtime.Props{Style: runtime.Style{Flex: 1, Align: runtime.Start}}, box)
			for _, width := range []float32{400, 150, 400} {
				t.Run(fmt.Sprint(width), func(t *testing.T) {
					ctx.w = width
					renderer.PaintTree(ctx, []*runtime.VNode{root}, theme.Light)
					if want := min(width, float32(200)); box.W != want {
						t.Fatalf("box width = %g, want %g", box.W, want)
					}
					_, textH := ctx.MeasureText(body.Text, box.W-20, renderer.TextStyle{FontSize: 13})
					if box.H != textH+20 || body.H != textH {
						t.Fatalf("wrapped text height = %g, box height = %g, want %g plus padding", body.H, box.H, textH)
					}
				})
			}
		})
	}
}
