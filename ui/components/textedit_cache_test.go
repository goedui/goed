package components

import (
	"testing"

	"github.com/goedui/goed/ui/renderer"
)

type fontChangingContext struct {
	mockContext
	calls int
}

func (c *fontChangingContext) MeasureText(text string, w float32, style renderer.TextStyle) (float32, float32) {
	width, height := c.mockContext.MeasureText(text, w, style)
	if style.FontFamily == "wide" {
		width *= 2
	}
	return width, height
}

func (c *fontChangingContext) LayoutText(text string, _ float32, style renderer.TextStyle) renderer.TextLayout {
	c.calls++
	width, _ := c.MeasureText(text, 0, style)
	return renderer.TextLayout{LineH: 20, LineCount: 1, FontFamily: style.FontFamily,
		Points: []renderer.TextPoint{{}, {Off: len(text), X: width}}}
}

func TestLayoutCacheReusesGeometryButInvalidatesFontChanges(t *testing.T) {
	st := &editState{}
	ctx := &fontChangingContext{}
	style := renderer.TextStyle{FontFamily: "narrow", FontSize: 13}
	first := layoutText(ctx, st, "unchanged text", 300, style)
	style.Color = renderer.RGB(12, 34, 56)
	if got := layoutText(ctx, st, "unchanged text", 300, style); got != first || ctx.calls != 1 {
		t.Fatal("color-only repaint should reuse text geometry")
	}
	style.FontFamily = "wide"
	second := layoutText(ctx, st, "unchanged text", 300, style)
	if second == first || second.pointAtLineEnd(0).x != first.pointAtLineEnd(0).x*2 || ctx.calls != 2 {
		t.Fatal("font change retained old caret geometry")
	}
	style.FontSize = 18
	third := layoutText(ctx, st, "unchanged text", 300, style)
	if third == second || third.pointAtLineEnd(0).x <= second.pointAtLineEnd(0).x || ctx.calls != 3 {
		t.Fatal("font-size change retained old caret geometry")
	}
}

func TestFallbackGlyphCacheInvalidatesFontChanges(t *testing.T) {
	st := &editState{}
	ctx := &mockContext{}
	style := renderer.TextStyle{FontSize: 13}
	first := layoutText(ctx, st, "same text", 300, style).pointAtLineEnd(0).x
	style.FontSize = 26
	second := layoutText(ctx, st, "same text", 300, style).pointAtLineEnd(0).x
	if second != first*2 {
		t.Fatalf("stale glyph widths: %.2f -> %.2f", first, second)
	}
}
