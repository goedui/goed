//go:build windows

package windows

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/goedui/goed/ui/renderer"
)

func TestTextLayoutCaretMatchesRenderedText(t *testing.T) {
	withDWrite(t, func(dwrite com) {
		c := &d2dContext{dwrite: dwrite}
		defer c.releaseFormats()
		style := renderer.TextStyle{FontFamily: "Segoe UI, Microsoft YaHei UI", FontSize: 13, NoWrap: true}
		for _, text := range []string{"AVATAR Toffee ffi", "hello 中文 world", "输入消息🙂继续", "abc   ", ""} {
			t.Run(text, func(t *testing.T) {
				lay := c.LayoutText(text, 0, style)
				if lay.LineCount != 1 || lay.LineH <= 0 || len(lay.Points) == 0 {
					t.Fatalf("missing native layout: %+v", lay)
				}
				last := lay.Points[len(lay.Points)-1]
				width, _ := c.MeasureText(text, 0, style)
				if last.Off != len(text) || math.Abs(float64(last.X-width)) > 0.05 {
					t.Fatalf("caret=%+v, rendered width=%.3f", last, width)
				}
				for _, p := range lay.Points {
					if p.Off < 0 || p.Off > len(text) || (p.Off < len(text) && !utf8.RuneStart(text[p.Off])) {
						t.Fatalf("caret split a UTF-8 character: %+v", p)
					}
				}
			})
		}
	})
}

func TestTextLayoutWrappedLineEdgesMatchDrawing(t *testing.T) {
	withDWrite(t, func(dwrite com) {
		c := &d2dContext{dwrite: dwrite}
		defer c.releaseFormats()
		style := renderer.TextStyle{FontFamily: "Segoe UI, Microsoft YaHei UI", FontSize: 13, LineSpacing: 20}
		for _, text := range []string{"中文 English mixed words over several lines", "first\n\n中文🙂 third\r\nlast\n"} {
			lay := c.LayoutText(text, 82, style)
			if lay.LineCount < 2 || lay.LineH != 20 {
				t.Fatalf("expected wrapped lines: %+v", lay)
			}
			for line := 0; line < lay.LineCount; line++ {
				first, last := -1, -1
				for i, p := range lay.Points {
					if p.Line == line {
						if first < 0 {
							first = i
						}
						last = i
					}
				}
				if first < 0 {
					t.Fatalf("missing caret positions for line %d", line)
				}
				start, end := lay.Points[first], lay.Points[last]
				lineStyle := style
				lineStyle.FontFamily, lineStyle.NoWrap = lay.FontFamily, true
				width, _ := c.MeasureText(strings.TrimRight(text[start.Off:end.Off], "\r\n"), 0, lineStyle)
				if math.Abs(float64(start.X)) > 0.05 || math.Abs(float64(end.X-width)) > 0.05 {
					t.Fatalf("line %d caret %.3f..%.3f does not match drawn width %.3f", line, start.X, end.X, width)
				}
			}
		}
	})
}
