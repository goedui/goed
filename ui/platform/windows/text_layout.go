//go:build windows

package windows

import (
	"crypto/sha256"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/theme"
)

const textFamilyCacheMaxEntries = 128

func (c *d2dContext) textFamily(style renderer.TextStyle, text string) string {
	family := style.FontFamily
	if family == "" {
		family = theme.Default.FontFamily
	}
	if !strings.Contains(family, ",") {
		return family
	}
	if c.families == nil {
		c.families = make(map[string]string, 8)
	}
	digest := sha256.Sum256([]byte(text))
	key := family + "\x00" + string(digest[:])
	if picked, ok := c.families[key]; ok {
		return picked
	}
	family = pickFamily(c.dwrite, family, theme.Default.FontFamily, text)
	if len(c.families) >= textFamilyCacheMaxEntries {
		clear(c.families)
	}
	c.families[key] = family
	return family
}

type textBoundary struct {
	bytes int
	units uint32
}

// LayoutText uses the same shaping and wrapping as DrawText. Measuring isolated
// runes loses kerning, ligatures and font fallback, placing the caret on glyphs.
func (c *d2dContext) LayoutText(text string, maxW float32, style renderer.TextStyle) renderer.TextLayout {
	if c.dwrite == 0 {
		return renderer.TextLayout{}
	}
	// Large documents retain the editor's bounded, sparse layout path.
	if len(text) > 64*1024 {
		return renderer.TextLayout{}
	}
	probe := text
	if probe == "" {
		probe = " "
	}
	style.FontFamily = c.textFamily(style, probe)
	style.Align, style.VAlign = renderer.AlignStart, renderer.AlignStart
	if maxW <= 0 {
		maxW, style.NoWrap = 1e6, true
	}
	format := c.textFormat(style, probe)
	if format == 0 {
		return renderer.TextLayout{}
	}
	buf, length := utf16Buf(probe)
	layout, err := createTextLayout(c.dwrite, &buf[0], length, format, maxW, 1e6)
	if err != nil {
		return renderer.TextLayout{}
	}
	defer release(layout)
	metrics, err := textLayoutMetrics(layout)
	if err != nil || metrics.lineCount == 0 || metrics.lineCount > length+1 {
		return renderer.TextLayout{}
	}
	lines := make([]dwriteLineMetrics, metrics.lineCount)
	var count uint32
	hr, _, _ := syscall.SyscallN(layout.slot(idxGetLineMetrics), uintptr(layout),
		uintptr(unsafe.Pointer(&lines[0])), uintptr(len(lines)), uintptr(unsafe.Pointer(&count)))
	if hresult(hr).failed() || count != uint32(len(lines)) {
		return renderer.TextLayout{}
	}
	out := renderer.TextLayout{LineCount: len(lines), FontFamily: style.FontFamily}
	for _, line := range lines {
		out.LineH = max(out.LineH, line.height)
	}
	if text == "" {
		out.Points = []renderer.TextPoint{{}}
		return out
	}
	boundaries := make([]textBoundary, 0, utf8.RuneCountInString(text)+1)
	var units uint32
	for offset, r := range text {
		boundaries = append(boundaries, textBoundary{offset, units})
		units++
		if r > 0xffff {
			units++
		}
	}
	boundaries = append(boundaries, textBoundary{len(text), units})
	out.Points = make([]renderer.TextPoint, 0, len(boundaries)+len(lines)-1)
	var start uint32
	first := 0
	for lineIndex, line := range lines {
		end := start + line.length - line.newlineLength
		for first < len(boundaries) && boundaries[first].units < start {
			first++
		}
		for i := first; i < len(boundaries) && boundaries[i].units <= end; i++ {
			position, trailing := boundaries[i].units, false
			// A soft-wrap boundary belongs to both lines. Query the preceding
			// glyph's trailing edge for the old line and its leading edge for the new.
			if position == end && i > first {
				position, trailing = boundaries[i-1].units, true
			}
			x, ok := textPositionX(layout, position, trailing)
			if !ok {
				return renderer.TextLayout{}
			}
			out.Points = append(out.Points, renderer.TextPoint{Off: boundaries[i].bytes, Line: lineIndex, X: x})
		}
		start += line.length
	}
	runtime.KeepAlive(buf)
	runtime.KeepAlive(lines)
	return out
}

type dwriteHitMetrics struct {
	textPosition, length     uint32
	left, top, width, height float32
	bidiLevel                uint32
	isText, isTrimmed        int32
}

func textPositionX(layout com, position uint32, trailing bool) (float32, bool) {
	var x, y float32
	var hit dwriteHitMetrics
	var edge uintptr
	if trailing {
		edge = 1
	}
	hr, _, _ := syscall.SyscallN(layout.slot(idxHitTestTextPosition), uintptr(layout),
		uintptr(position), edge, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&hit)))
	return x, !hresult(hr).failed()
}
