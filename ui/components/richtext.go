package components

import (
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TextRun preserves inline formatting while a paragraph wraps across lines.
type TextRun struct {
	Text                                  string
	Color                                 runtime.Color
	Bold, Italic, Code, Underline, Strike bool
	OnClick                               func()
}

type richFragment struct {
	text       string
	x, y, w, h float32
	style      renderer.TextStyle
	run        TextRun
}

type richFlowKey struct {
	width, padding, lineHeight, dpi float32
	style                           renderer.TextStyle
	text, codeFamily                string
	runs                            uint64
}

type richFlowMemo struct {
	key       richFlowKey
	fragments []richFragment
	height    float32
}

func init() {
	renderer.Register("richtext", renderer.Widget{Measure: measureRichText, Layout: layoutRichText, Paint: paintRichText})
}

func RichText(p runtime.Props, runs ...TextRun) *runtime.VNode {
	n := runtime.H("richtext", p)
	n.Attrs["runs"] = runs
	var text strings.Builder
	for _, run := range runs {
		text.WriteString(run.Text)
	}
	n.Text = text.String()
	return n
}

func richStyle(base renderer.TextStyle, run TextRun) renderer.TextStyle {
	if base.FontSize <= 0 {
		base.FontSize = 13
	}
	if run.Bold {
		base.Weight = 700
	}
	base.Italic = run.Italic
	if run.Color.A > 0 {
		base.Color = renderer.ColorFrom(run.Color)
	}
	if run.Code {
		base.FontFamily = "Consolas"
		base.FontSize *= .95
	}
	base.NoWrap = true
	return base
}

func richNodeStyle(n *runtime.VNode, base renderer.TextStyle, run TextRun) renderer.TextStyle {
	style := richStyle(base, run)
	if family, ok := n.Attrs["codeFontFamily"].(string); ok && run.Code && family != "" {
		style.FontFamily = family
	}
	return style
}

// Keep words together, with rune boundaries for CJK and overlong identifiers.
func walkRichTokens(text string, visit func(string)) {
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			visit(word.String())
			word.Reset()
		}
	}
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		switch {
		case r == '\r':
			i += size
			continue
		case r == '\n' || unicode.IsSpace(r):
			flush()
			visit(text[i : i+size])
			i += size
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r):
			flush()
			start, count := i, 0
			for i < len(text) && count < 32 {
				next, width := utf8.DecodeRuneInString(text[i:])
				if !unicode.Is(unicode.Han, next) && !unicode.Is(unicode.Hiragana, next) && !unicode.Is(unicode.Katakana, next) {
					break
				}
				i += width
				count++
			}
			visit(text[start:i])
		default:
			word.WriteString(text[i : i+size])
			i += size
			if word.Len() >= 256 {
				flush()
			}
		}
	}
	flush()
}

func richRunsSignature(runs []TextRun) uint64 {
	var signature uint64 = 1469598103934665603
	for _, run := range runs {
		signature ^= uint64(len(run.Text))
		signature *= 1099511628211
		signature ^= uint64(math.Float32bits(run.Color.R)) | uint64(math.Float32bits(run.Color.G))<<32
		signature *= 1099511628211
		signature ^= uint64(math.Float32bits(run.Color.B)) | uint64(math.Float32bits(run.Color.A))<<32
		signature *= 1099511628211
		flags := uint64(0)
		if run.Bold {
			flags |= 1
		}
		if run.Italic {
			flags |= 2
		}
		if run.Code {
			flags |= 4
		}
		if run.Underline {
			flags |= 8
		}
		if run.Strike {
			flags |= 16
		}
		if run.OnClick != nil {
			flags |= 32
		}
		signature ^= flags
		signature *= 1099511628211
	}
	return signature
}

func richFlowCached(c renderer.Context, n *runtime.VNode, width float32, base renderer.TextStyle) ([]richFragment, float32) {
	lineHeight, _ := n.Attrs["lineHeight"].(float32)
	codeFamily, _ := n.Attrs["codeFontFamily"].(string)
	runs, _ := n.Attrs["runs"].([]TextRun)
	key := richFlowKey{width, n.Style.Padding, lineHeight, c.DPI(), base, n.Text, codeFamily, richRunsSignature(runs)}
	if memo, ok := n.Attrs["richFlowMemo"].(richFlowMemo); ok && memo.key == key {
		return memo.fragments, memo.height
	}
	fragments, height := richFlow(c, n, width, base)
	n.Attrs["richFlowMemo"] = richFlowMemo{key: key, fragments: fragments, height: height}
	return fragments, height
}

func richFlow(c renderer.Context, n *runtime.VNode, width float32, base renderer.TextStyle) ([]richFragment, float32) {
	pad := n.Style.Padding
	width -= 2 * pad
	if width < 1 {
		width = 1
	}
	runs, _ := n.Attrs["runs"].([]TextRun)
	lineH := base.FontSize * 1.6
	if height, ok := n.Attrs["lineHeight"].(float32); ok && height > 0 {
		lineH = height
	}
	if lineH < 20 {
		lineH = 20
	}
	probe := base
	probe.NoWrap = true
	_, measuredH := c.MeasureText("Mg中", 100000, probe)
	if measuredH > lineH {
		lineH = measuredH
	}
	x, y := float32(0), float32(0)
	var result []richFragment
	var add func(string, TextRun, renderer.TextStyle)
	add = func(text string, run TextRun, style renderer.TextStyle) {
		if text == "\n" {
			x = 0
			y += lineH
			return
		}
		// Measure the merged string rather than summing token widths: multi-font
		// fallback (e.g. "Segoe UI, Microsoft YaHei UI") can switch the entire
		// merged fragment to a wider font once CJK joins Latin, clipping the tail.
		triedMerge := false
		if count := len(result); count > 0 {
			last := &result[count-1]
			if canMergeRichFragment(*last, y, x, run, style) {
				triedMerge = true
				candidate := last.text + text
				mergedW, mergedH := c.MeasureText(candidate, 100000, style)
				if last.x+mergedW <= width {
					last.text = candidate
					last.w = mergedW
					if mergedH > last.h {
						last.h = mergedH
					}
					x = last.x + mergedW
					return
				}
			}
		}
		w, h := c.MeasureText(text, 100000, style)
		if w > width && utf8.RuneCountInString(text) > 1 {
			for _, r := range text {
				add(string(r), run, style)
			}
			return
		}
		if x > 0 && (triedMerge || x+w > width) {
			x = 0
			y += lineH
		}
		if h < lineH {
			h = lineH
		}
		result = append(result, richFragment{text: text, x: x, y: y, w: w, h: h, style: style, run: run})
		x += w
	}
	for _, run := range runs {
		style := richNodeStyle(n, base, run)
		walkRichTokens(run.Text, func(token string) { add(token, run, style) })
	}
	if len(result) == 0 {
		return nil, 0
	}
	return result, y + lineH + 2*pad
}

func canMergeRichFragment(last richFragment, y, x float32, run TextRun, style renderer.TextStyle) bool {
	return last.y == y &&
		last.x+last.w == x &&
		last.style == style &&
		last.run.Code == run.Code &&
		last.run.Underline == run.Underline &&
		last.run.Strike == run.Strike &&
		last.run.OnClick == nil &&
		run.OnClick == nil
}

func measureRichText(c renderer.Context, n *runtime.VNode, maxW, _ float32, style renderer.TextStyle, _ theme.Theme) (float32, float32) {
	if n.Style.Width <= 0 && maxW <= 0 {
		limit := float32(1e6)
		if n.Style.MaxWidth > 0 {
			limit = n.Style.MaxWidth
		}
		fragments, height := richFlowCached(c, n, limit, style)
		var maxRight float32
		for _, f := range fragments {
			if right := f.x + f.w; right > maxRight {
				maxRight = right
			}
		}
		width := maxRight + 2*n.Style.Padding
		if n.Style.MaxWidth > 0 {
			width = min(width, n.Style.MaxWidth)
		}
		return width, height
	}
	width := renderer.InnerWidth(n, maxW) + 2*n.Style.Padding
	if n.Style.MaxWidth > 0 {
		width = min(width, n.Style.MaxWidth)
	}
	_, height := richFlowCached(c, n, width, style)
	return width, height
}

func layoutRichText(c renderer.Context, n *runtime.VNode, x, y, w, h float32, style renderer.TextStyle, _ theme.Theme) {
	n.X, n.Y, n.W, n.H = x, y, w, h
	fragments, _ := richFlowCached(c, n, w, style)
	n.Attrs["fragments"] = fragments
	n.Children = nil
	for _, fragment := range fragments {
		if fragment.run.OnClick == nil {
			continue
		}
		child := runtime.Text(runtime.Props{OnClick: fragment.run.OnClick}, fragment.text)
		child.X, child.Y, child.W, child.H = x+n.Style.Padding+fragment.x, y+n.Style.Padding+fragment.y, fragment.w, fragment.h
		n.Children = append(n.Children, child)
	}
}

func paintRichText(c renderer.Context, n *runtime.VNode, _ renderer.TextStyle, th theme.Theme) {
	renderer.PaintBackground(c, n)
	fragments, _ := n.Attrs["fragments"].([]richFragment)
	for _, f := range fragments {
		x, y := n.X+n.Style.Padding+f.x, n.Y+n.Style.Padding+f.y
		if f.run.Code {
			background := th.Separator
			if color, ok := n.Attrs["codeBackground"].(runtime.Color); ok {
				background = color
			}
			c.FillRoundedRect(x-1, y+1, f.w+2, f.h-2, 3, renderer.ColorFrom(background))
		}
		drawW := f.w + .5
		if f.style.Align == renderer.AlignStart {
			if remain := n.W - n.Style.Padding - f.x; remain > drawW {
				drawW = min(f.w+2, remain)
			}
		}
		c.DrawText(f.text, x, y, drawW, f.h, f.style)
		if f.run.Underline {
			c.DrawLine(x, y+f.h-3, x+f.w, y+f.h-3, f.style.Color, 1)
		}
		if f.run.Strike {
			c.DrawLine(x, y+f.h*.55, x+f.w, y+f.h*.55, f.style.Color, 1)
		}
	}
}
