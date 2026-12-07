//go:build js && wasm

package web

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/theme"
)

type fontKey struct {
	family string
	size   float32
	weight int
	italic bool
}

type fontMetrics struct {
	css    string
	lineH  float32
	ascent float32
	widths map[rune]float32
	side   float32 // Width of HH, shared by all rune advance measurements.
}

func (c *canvasContext) clearFontCache() {
	clear(c.fonts)
	c.textMeasures = textMeasureCache{}
	c.lastFont = ""
}

// DrawText 与 MeasureText 共用同一套折行与字体度量（见 wrapLines）。
//
// 对齐语义对齐 windows 后端：maxW / maxH 小于等于 0 时按整个画布算；VAlign 按
// **全部行**算起始 y，再按 maxH 限高截行——DirectWrite 是「先排版、再按矩形裁」
// （居中时溢出对称），这里简化成从顶部截。
func (c *canvasContext) DrawText(text string, x, y, maxW, maxH float32, style renderer.TextStyle) {
	if text == "" {
		return
	}
	if maxW <= 0 {
		maxW = c.width
	}
	if maxH <= 0 {
		maxH = c.height
	}
	f := c.fontFor(style)
	wrapW := maxW
	if style.NoWrap {
		wrapW = 0
	}
	lines := c.textLayout(text, wrapW, f).wrapped
	lineH := f.lineH
	if style.LineSpacing > 0 {
		lineH = style.LineSpacing
	}
	totalH := float32(len(lines)) * lineH
	startY := y
	switch style.VAlign {
	case renderer.AlignCenter:
		startY = y + (maxH-totalH)/2
	case renderer.AlignEnd:
		startY = y + maxH - totalH
	}
	limit := len(lines)
	if !style.NoWrap && maxH > 0 {
		maxLines := int(maxH / lineH)
		if maxLines < 1 {
			maxLines = 1
		}
		if limit > maxLines {
			limit = maxLines
		}
	}
	c.selectFont(f)
	c.fillColor(style.Color)
	baseline := lineBaseline(lineH, f)
	for i := 0; i < limit; i++ {
		line := lines[i]
		if line == "" {
			continue
		}
		sx := x
		switch style.Align {
		case renderer.AlignCenter:
			sx = x + (maxW-c.measureTextLayout(line, 0, f).width)/2
		case renderer.AlignEnd:
			sx = x + maxW - c.measureTextLayout(line, 0, f).width
		}
		// textBaseline 用 alphabetic。基线取行盒的 0.8：编辑器强制行距时
		// DirectWrite 也是 baseline = spacing*0.8，光标按这个比例画。
		// 用 fontBoundingBoxAscent 会把字顶顶到行盒顶，光标却按 0.8 停在中间。
		c.ctx.Call("fillText", line, sx, startY+float32(i)*lineH+baseline)
	}
}

func (c *canvasContext) MeasureText(text string, maxW float32, style renderer.TextStyle) (float32, float32) {
	if text == "" {
		return 0, 0
	}
	f := c.fontFor(style)
	if style.NoWrap {
		maxW = 0
	} else if maxW <= 0 {
		maxW = 1e6
	}
	m := c.measureTextLayout(text, maxW, f)
	lineH := f.lineH
	if style.LineSpacing > 0 {
		lineH = style.LineSpacing
	}
	return m.width, float32(m.lines) * lineH
}

func (c *canvasContext) measureTextLayout(text string, maxW float32, f *fontMetrics) *textMeasure {
	m := c.textLayout(text, maxW, f)
	if m.measured {
		return m
	}
	for _, line := range m.wrapped {
		m.width = max(m.width, c.lineBoxWidth(line, f))
	}
	m.measured = true
	return m
}

// lineBoxWidth 是这一行在布局里需要的宽度。
//
// wrapLines 按单字宽度累加决定断行，画字则用整串 measureText。
// canvas 上这两套数字经常差零点几个像素（kerning / 亚像素取整）。
// 只报整串宽度的话，布局给的盒子会刚好让最后一个字被折到下一行，
// 再被单行高度裁掉——状态栏「Esc 取消」就只剩「Esc 取」。
func (c *canvasContext) lineBoxWidth(line string, f *fontMetrics) float32 {
	w := c.measureLine(line, f)
	var sum float32
	for _, r := range line {
		sum += c.runeWidth(f, r)
	}
	if sum > w {
		w = sum
	}
	return float32(math.Ceil(float64(w)))
}

// LayoutText 报告和 DrawText 同一套折行与步进，编辑框用它摆光标。
func (c *canvasContext) LayoutText(text string, maxW float32, style renderer.TextStyle) renderer.TextLayout {
	f := c.fontFor(style)
	lineH := f.lineH
	if style.LineSpacing > 0 {
		lineH = style.LineSpacing
	}
	if maxW <= 0 {
		maxW = 1e6
	}
	if style.NoWrap {
		maxW = 0
	}
	lines := c.textLayout(text, maxW, f).wrapped
	out := renderer.TextLayout{LineH: lineH, LineCount: len(lines), Points: make([]renderer.TextPoint, 0, utf8.RuneCountInString(text)+len(lines))}
	off := 0
	for li, line := range lines {
		out.Points = append(out.Points, renderer.TextPoint{Off: off, Line: li, X: 0})
		// 前缀整串宽，和 fillText 同一套字距。单字累加会把光标越推越偏。
		for i := 0; i < len(line); {
			_, size := utf8.DecodeRuneInString(line[i:])
			end := i + size
			off += size
			out.Points = append(out.Points, renderer.TextPoint{
				Off: off, Line: li, X: c.measureLine(line[:end], f),
			})
			i = end
		}
		if li+1 < len(lines) && off < len(text) && text[off] == '\n' {
			off++
		}
	}
	if len(out.Points) == 0 {
		out.Points = []renderer.TextPoint{{Off: 0, Line: 0, X: 0}}
		out.LineCount = 1
	}
	return out
}

// Cache hits need no Canvas calls, including when rich text alternates fonts.
func (c *canvasContext) fontFor(st renderer.TextStyle) *fontMetrics {
	st = normalizeFont(st)
	key := fontKey{st.FontFamily, st.FontSize, st.Weight, st.Italic}
	f, ok := c.fonts[key]
	if !ok {
		if len(c.fonts) >= maxCachedFonts {
			c.clearFontCache()
		}
		f = c.buildFont(st)
		c.fonts[key] = f
	}
	return f
}

func (c *canvasContext) selectFont(f *fontMetrics) {
	if c.lastFont != f.css {
		c.ctx.Set("font", f.css)
		c.lastFont = f.css
	}
}

func (c *canvasContext) buildFont(st renderer.TextStyle) *fontMetrics {
	css := fontCSS(st)
	f := &fontMetrics{css: css, widths: map[rune]float32{}}
	c.selectFont(f)
	f.side = c.measureLine("HH", f)
	size := st.FontSize
	if size <= 0 {
		size = theme.Default.FontSize
	}
	m := c.ctx.Call("measureText", "Mg")
	asc, okA := jsNumber(m.Get("fontBoundingBoxAscent"))
	desc, okD := jsNumber(m.Get("fontBoundingBoxDescent"))
	if !okA || asc <= 0 {
		// fontBoundingBox* 是较新的属性。取不到就退回「em 框」的常见比例，
		// 行高会略偏，但量宽/画字仍然一致，不会错位。
		asc = float64(size) * 0.8
	}
	if !okD || desc <= 0 {
		desc = float64(size) * 0.2
	}
	f.ascent = float32(asc)
	f.lineH = float32(asc + desc)
	if f.lineH <= 0 {
		f.lineH = size * 1.2
	}
	return f
}

// FontMetrics 报告行盒度量。强制行距时基线是行高的 0.8，和 DirectWrite
// UNIFORM 一致；否则用字体自己的 fontBoundingBoxAscent。
func (c *canvasContext) FontMetrics(style renderer.TextStyle) (renderer.FontMetrics, bool) {
	f := c.fontFor(style)
	lineH := f.lineH
	if style.LineSpacing > 0 {
		lineH = style.LineSpacing
	}
	ascent := f.ascent
	if style.LineSpacing > 0 {
		ascent = lineH * 0.8
	}
	if ascent > lineH {
		ascent = lineH
	}
	if ascent < 0 {
		ascent = 0
	}
	return renderer.FontMetrics{Ascent: ascent, Descent: lineH - ascent}, f.lineH > 0
}

func (c *canvasContext) measureLine(line string, f *fontMetrics) float32 {
	if line == "" {
		return 0
	}
	c.selectFont(f)
	return float32(c.ctx.Call("measureText", line).Get("width").Float())
}

// runeWidth 是编辑框光标用的步进。canvas 的 measureText(单字) 和
// measureText(整串) 差在字距上：密码点、拉丁字母会越积越偏。
// 用「前缀整串宽之差」才和 fillText 画出来的位置一致。
func (c *canvasContext) runeWidth(f *fontMetrics, r rune) float32 {
	if w, ok := f.widths[r]; ok {
		return w
	}
	w := c.advanceOf(f, string(r))
	if len(f.widths) >= maxCachedRunes {
		clear(f.widths)
	}
	f.widths[r] = w
	return w
}

func (c *canvasContext) advanceOf(f *fontMetrics, s string) float32 {
	if s == "" {
		return 0
	}
	// 夹在同一对字母中间量，字距和单独量一个字符不一样。
	// "H"+s+"H" 的增量才是这段文字在句子里的步进。
	full := c.measureLine("H"+s+"H", f)
	w := full - f.side
	if w < 0 {
		w = 0
	}
	return w
}

// lineBaseline 是这一行的基线，相对行顶。
// 一律用行高的 0.8：编辑器光标、DirectWrite UNIFORM 都是这个比例。
// 自然行距时 fontBoundingBoxAscent 经常大于行高，字会画出格子、和光标错开。
func lineBaseline(lineH float32, f *fontMetrics) float32 {
	if lineH > 0 {
		return lineH * 0.8
	}
	if f != nil && f.ascent > 0 {
		return f.ascent
	}
	return 0
}

// wrapLines 按宽度折行。**必须与编辑框自己的排版一致**：ui/components 的
// inputLayout.build 是「逐 rune 累加步进、超过 wrapW 就断行、不在空格处提前
// 断开」，这里用同一套规则，光标落点 / 选区高亮才会和画出来的字对齐。
//
// 反过来如果这里改用 measureText(整行) 去试宽，得到的断点会和编辑框算的
// 差一两个字——那个差异在点选文本时非常明显（点在第 3 个字符上，光标落在
// 第 5 个字符后面）。
//
// \n 是硬换行，NoWrap 只关掉软折行、不关硬换行。
func (c *canvasContext) wrapLines(text string, maxW float32, f *fontMetrics, noWrap bool) []string {
	if noWrap || maxW <= 0 {
		return strings.Split(text, "\n")
	}
	lines := make([]string, 0, 4)
	start := 0
	var x float32
	for i, r := range text {
		if r == '\n' {
			lines = append(lines, text[start:i])
			start = i + 1
			x = 0
			continue
		}
		w := c.runeWidth(f, r)
		if x+w > maxW && i > start {
			lines = append(lines, text[start:i])
			start = i
			x = w
			continue
		}
		x += w
	}
	lines = append(lines, text[start:])
	return lines
}

// fontCSS 组装 canvas 的 font 串（font-style font-weight font-size font-family）。
func fontCSS(st renderer.TextStyle) string {
	st = normalizeFont(st)
	var b strings.Builder
	if st.Italic {
		b.WriteString("italic ")
	}
	b.WriteString(strconv.Itoa(st.Weight))
	b.WriteByte(' ')
	b.WriteString(strconv.FormatFloat(float64(st.FontSize), 'f', -1, 32))
	b.WriteString("px ")
	b.WriteString(quoteFamily(st.FontFamily))
	// 主题里的字体名是 Windows 的（Segoe UI）。浏览器上必须挂一串回退，
	// 否则换台机器就掉到 serif 了。回退串不影响度量一致性：量宽与画字
	// 用的是同一个 font 串，浏览器自己会选同一套字体。
	b.WriteString(`, "Segoe UI", system-ui, -apple-system, "Helvetica Neue", Arial, "Microsoft YaHei", "PingFang SC", "Noto Sans SC", sans-serif`)
	return b.String()
}

// quoteFamily 给带空格的字体名加引号。已经写成字体列表（含逗号）的原样返回。
func quoteFamily(name string) string {
	if name == "" || strings.ContainsAny(name, ",") {
		return name
	}
	if strings.ContainsAny(name, "\"'") {
		return name
	}
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if ch == ' ' || ch == '-' || ch == '_' || (ch >= '0' && ch <= '9') ||
			(ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') {
			continue
		}
		// 非 ASCII（中文家族名）也要引起来。
		return `"` + name + `"`
	}
	if strings.ContainsAny(name, " -") {
		return `"` + name + `"`
	}
	return name
}
