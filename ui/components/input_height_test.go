package components

import (
	"fmt"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

type inputHeightContext struct {
	mockContext
	dpi float32
}

func (c *inputHeightContext) DPI() float32 { return c.dpi }

// Emulate the taller line box of a Latin/CJK fallback font.
func (c *inputHeightContext) MeasureText(text string, _ float32, style renderer.TextStyle) (float32, float32) {
	h := float32(21)
	if style.LineSpacing > 0 {
		h = style.LineSpacing
	}
	return float32(len([]rune(text))) * style.FontSize * .6, h
}

func TestCompactInputKeepsFullLineAndCaretInsideBorder(t *testing.T) {
	cases := []struct {
		name, value, placeholder string
		password                 bool
	}{
		{name: "url", value: "https://api.example.com/v1"},
		{name: "model", value: "gpt-6.1-sol"},
		{name: "cjk", value: "模型配置 Agjpqy"},
		{name: "placeholder", placeholder: "请输入模型 ID / API URL"},
		{name: "password", value: "example-key", password: true},
	}
	for _, dpi := range []float32{96, 120, 144} {
		for _, height := range []float32{24, 26, 32, 38} {
			for _, tc := range cases {
				t.Run(fmt.Sprintf("%s/h%.0f/dpi%.0f", tc.name, height, dpi), func(t *testing.T) {
					id := "compact-input-height"
					ResetInputState(id)
					t.Cleanup(func() { ResetInputState(id); runtime.SetFocus("") })
					n := Input(runtime.Props{ID: id, Value: tc.value, Placeholder: tc.placeholder, Password: tc.password})
					n.X, n.Y, n.W, n.H = 10, 20, 300, height
					runtime.SetFocus(id)
					ctx := &inputHeightContext{dpi: dpi}
					paintInput(ctx, n, renderer.TextStyle{FontSize: 13}, theme.Dark)
					if len(ctx.draws) != 1 {
						t.Fatalf("text draw count=%d", len(ctx.draws))
					}
					draw := ctx.draws[0]
					lineH := stateFor(n).layout.lineH
					if draw.h < lineH {
						t.Errorf("text rectangle clips line: height %.2f < line %.2f", draw.h, lineH)
					}
					if draw.y < n.Y+1 || draw.y+lineH > n.Y+n.H-1 {
						t.Errorf("line %.2f..%.2f crosses inner border %.2f..%.2f",
							draw.y, draw.y+lineH, n.Y+1, n.Y+n.H-1)
					}
					if d := draw.y + lineH/2 - (n.Y + n.H/2); absf(d) > .01 {
						t.Errorf("line center is offset by %.2f DIP", d)
					}
					_, cy, _, ch, ok := FocusedCaretRect()
					if !ok || cy < n.Y+1 || cy+ch > n.Y+n.H-1 {
						t.Errorf("caret %.2f..%.2f crosses inner border", cy, cy+ch)
					}
				})
			}
		}
	}
}
