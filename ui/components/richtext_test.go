package components

import (
	"strings"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestRichTextNaturalWidthAndCJKWrapping(t *testing.T) {
	ctx := &mockContext{w: 500, h: 600}
	n := RichText(runtime.Props{}, TextRun{Text: "Chinese 中文 identifierLongerThanTheLine"})
	w, h := measureRichText(ctx, n, 0, 0, renderer.TextStyle{FontSize: 13}, theme.Dark)
	if w <= 100 || h > 25 {
		t.Fatalf("natural paragraph measured %gx%g", w, h)
	}
	_, wrapped := measureRichText(ctx, n, 80, 0, renderer.TextStyle{FontSize: 13}, theme.Dark)
	if wrapped <= h {
		t.Fatal("narrow paragraph did not wrap")
	}
	layoutRichText(ctx, n, 20, 30, 80, wrapped, renderer.TextStyle{FontSize: 13}, theme.Dark)
	fragments := n.Attrs["fragments"].([]richFragment)
	var text strings.Builder
	for _, f := range fragments {
		text.WriteString(f.text)
		if f.x+f.w > 80.1 {
			t.Fatalf("fragment %q runs past paragraph width", f.text)
		}
		if f.y+f.h > wrapped+.1 {
			t.Fatalf("fragment %q runs past measured height", f.text)
		}
	}
	if text.String() != n.Text {
		t.Fatalf("wrapping lost text: %q", text.String())
	}
}

func TestRichTextCachesTokenizationAndMeasurement(t *testing.T) {
	ctx := &mockContext{w: 240, h: 300}
	n := RichText(runtime.Props{Style: runtime.Style{Width: 220}}, TextRun{Text: strings.Repeat("这是用于测量缓存的较长 Markdown 段落 text with repeated words. ", 20)})
	style := renderer.TextStyle{FontSize: 14, FontFamily: "Inter"}
	_, _ = measureRichText(ctx, n, 220, 0, style, theme.Dark)
	measured := ctx.measureCalls
	if measured == 0 {
		t.Fatal("initial layout did not measure text")
	}
	layoutRichText(ctx, n, 0, 0, 220, 200, style, theme.Dark)
	_, _ = measureRichText(ctx, n, 220, 0, style, theme.Dark)
	if ctx.measureCalls != measured {
		t.Fatalf("cached rich text measured again: %d -> %d calls", measured, ctx.measureCalls)
	}
}

func TestRichTextLinksHaveSeparateHitAreasAfterWrap(t *testing.T) {
	clicked := 0
	n := RichText(runtime.Props{Style: runtime.Style{Width: 110}},
		TextRun{Text: "plain "}, TextRun{Text: "link-long-enough-to-wrap", Bold: true, Underline: true, OnClick: func() { clicked++ }}, TextRun{Text: " tail"})
	ctx := &mockContext{w: 200, h: 500}
	root := VStack(runtime.Props{Style: runtime.Style{Flex: 1}}, n)
	renderer.PaintTree(ctx, []*runtime.VNode{root}, theme.Dark)
	hits := runtime.CollectHits([]*runtime.VNode{n})
	if len(hits) < 2 {
		t.Fatalf("wrapped link has only %d hit area(s)", len(hits))
	}
	for _, hit := range hits {
		if hit.X < n.X || hit.X+hit.W > n.X+n.W+.1 || hit.Y+hit.H > n.Y+n.H+.1 {
			t.Fatalf("link hit extends beyond its paragraph: %+v", hit)
		}
		hit.OnClick()
	}
	if clicked != len(hits) {
		t.Fatal("link callback missing")
	}
}

func TestRichTextCodePreservesIndentationAndStyles(t *testing.T) {
	n := RichText(runtime.Props{Style: runtime.Style{Width: 300}},
		TextRun{Text: "    return ", Color: runtime.RGB(10, 20, 30)}, TextRun{Text: "true", Bold: true})
	ctx := &mockContext{w: 400, h: 100}
	renderer.PaintTree(ctx, []*runtime.VNode{n}, theme.Dark)
	var rendered string
	bold := false
	for _, d := range ctx.draws {
		rendered += d.text
		bold = bold || d.style.Weight == 700
	}
	if rendered != "    return true" || !bold {
		t.Fatalf("code rendering = %q, bold=%v", rendered, bold)
	}
}

type fallbackFontContext struct {
	mockContext
}

// Emulate Windows pickFamily("Segoe UI, Microsoft YaHei UI"): Latin-only runs
// measure narrower in the first font, while mixed Latin+CJK runs fall back to
// the wider CJK font for the whole string.
func (m *fallbackFontContext) MeasureText(text string, _ float32, style renderer.TextStyle) (float32, float32) {
	m.measureCalls++
	hasCJK := false
	for _, r := range text {
		if r >= 0x4e00 && r <= 0x9fff {
			hasCJK = true
			break
		}
	}
	var width float32
	for _, r := range text {
		switch {
		case r >= 0x4e00 && r <= 0x9fff:
			width += style.FontSize
		case hasCJK:
			width += style.FontSize * 0.65
		default:
			width += style.FontSize * 0.45
		}
	}
	return width, style.FontSize * 1.25
}

func TestRichTextMergedFragmentMeasuresWithMergedText(t *testing.T) {
	const line = "DWM 边框失败缓存 + GDI 区域差集手绘 1px 轮廓"
	n := RichText(runtime.Props{Style: runtime.Style{Width: 600, FontSize: 13}}, TextRun{Text: line, Bold: true})
	root := VStack(runtime.Props{Style: runtime.Style{Flex: 1}}, n)
	ctx := &fallbackFontContext{mockContext: mockContext{w: 700, h: 120}}
	renderer.PaintTree(ctx, []*runtime.VNode{root}, theme.Dark)
	fragments, _ := n.Attrs["fragments"].([]richFragment)
	if len(fragments) != 1 {
		t.Fatalf("expected one merged fragment, got %d", len(fragments))
	}
	wantW, _ := ctx.MeasureText(fragments[0].text, 100000, fragments[0].style)
	if fragments[0].w+0.01 < wantW {
		t.Fatalf("merged fragment width %.2f < actual merged text width %.2f (would clip %q)", fragments[0].w, wantW, fragments[0].text)
	}
	if len(ctx.draws) != 1 || ctx.draws[0].w < wantW {
		t.Fatalf("DrawText clip width %.2f < actual width %.2f", ctx.draws[0].w, wantW)
	}
}

func TestRichTextWrapsWhenMergedMixedScriptExceedsWidth(t *testing.T) {
	const line = "DWM 边框失败缓存 + GDI 区域差集手绘 1px 轮廓"
	style := renderer.TextStyle{FontFamily: "Segoe UI, Microsoft YaHei UI", FontSize: 13}
	ctx := &fallbackFontContext{mockContext: mockContext{w: 700, h: 200}}
	bold := style
	bold.Weight = 700
	bold.NoWrap = true
	fullW, _ := ctx.MeasureText(line, 100000, bold)
	// Narrower than the merged CJK-font width, so the line must wrap instead of overflowing.
	narrow := fullW - 6
	n := RichText(runtime.Props{Style: runtime.Style{Width: narrow, FontSize: 13}}, TextRun{Text: line, Bold: true})
	root := VStack(runtime.Props{Style: runtime.Style{Flex: 1}}, n)
	renderer.PaintTree(ctx, []*runtime.VNode{root}, theme.Dark)
	fragments, _ := n.Attrs["fragments"].([]richFragment)
	if len(fragments) < 2 {
		t.Fatalf("expected line to wrap at width %.2f (full=%.2f), got %d fragment(s)", narrow, fullW, len(fragments))
	}
	var joined strings.Builder
	for _, f := range fragments {
		joined.WriteString(f.text)
		actualW, _ := ctx.MeasureText(f.text, 100000, f.style)
		if f.w+0.01 < actualW {
			t.Fatalf("fragment %q width %.2f < actual %.2f", f.text, f.w, actualW)
		}
		if f.x+f.w > narrow+0.01 {
			t.Fatalf("fragment %q overflows width %.2f: x=%.2f w=%.2f", f.text, narrow, f.x, f.w)
		}
	}
	if joined.String() != line {
		t.Fatalf("wrapped text = %q, want %q", joined.String(), line)
	}
}
