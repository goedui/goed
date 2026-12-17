// 编辑框的绘制：背景 / 边框 / 文本 / 选区 / 组合串下划线 / 光标 / 滚动条。
//
// 绘制是唯一把「滚动偏移」写回状态的地方（光标跟随会改它），因此钳制函数
// clampScrollY 也放在这里，滚轮（textarea.go）复用同一个边界。
package components

import (
	"strings"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func editorTextAlign(n *runtime.VNode) renderer.Align {
	switch renderer.AttrString(n, "textalign") {
	case "ctr", "center":
		return renderer.AlignCenter
	case "r", "end", "right":
		return renderer.AlignEnd
	default:
		return renderer.AlignStart
	}
}

func editorAlignOffset(n *runtime.VNode, lay *inputLayout, line int) float32 {
	if n == nil || lay == nil || line < 0 {
		return 0
	}
	align := editorTextAlign(n)
	if align == renderer.AlignStart {
		return 0
	}
	free := n.W - 2*inputPad - lay.pointAtLineEnd(line).x
	if free <= 0 {
		return 0
	}
	if align == renderer.AlignCenter {
		return free / 2
	}
	return free
}

// drawEditorText 按固定行距逐行画。一次把多行交给后端时，它用自己的行距，
// 和光标的行距差零点几像素，换行越多差得越多。
func drawEditorText(ctx renderer.Context, text string, x, y, w, h, lineH float32, style renderer.TextStyle) {
	if text == "" || lineH <= 0 {
		return
	}
	style.LineSpacing = lineH
	// 一次画完这一段。逐行画会把视口外的行也画上，而且每行一个 DrawText。
	// 行距已经由 LineSpacing 定死，和光标是同一格。
	if style.NoWrap {
		ctx.DrawText(text, x, y, w+8192, lineH*float32(strings.Count(text, "\n")+4), style)
		return
	}
	ctx.DrawText(text, x, y, w, h, style)
}

// clampScrollY 把多行滚动偏移钳进 [0, 内容高度-可视高度]。
//
// 滚轮与绘制必须共用这一个边界函数：此前滚轮自由设值、只有绘制钳制，于是滚轮设了
// 48、下一帧被收成 47，偏移在两帧之间抖动。内容高度取自最近一次布局，还没布局过时
// 只保证非负，等下一帧再收进边界。

// revealCaretX 让横向视口跟着光标走，停在行末。
// 光标在视口里时不动；出了右边界就贴着右沿走，出了左边界就贴着左沿走。
// 行比视口短时回到 0。
func revealCaretX(st *editState, caretX, lineEnd, viewW float32) float32 {
	off := st.scrollX
	if viewW <= 0 {
		return 0
	}
	maxOff := lineEnd - viewW
	if maxOff < 0 {
		maxOff = 0
	}
	switch {
	case caretX-off < 0:
		off = caretX
	case caretX-off > viewW:
		off = caretX - viewW
	}
	if off < 0 {
		off = 0
	}
	if off > maxOff {
		off = maxOff
	}
	return off
}

func clampScrollY(st *editState, viewH float32) float32 {
	off := st.scrollY
	if st.layout != nil {
		maxOff := float32(st.layout.maxLine+1)*st.layout.lineH + 2*inputTopPad - viewH
		if maxOff < 0 {
			maxOff = 0
		}
		if off > maxOff {
			off = maxOff
		}
	}
	if off < 0 {
		off = 0
	}
	return off
}

// editPaint 是绘制开关，只描述「怎么画」。别往这里塞滚动偏移：权威副本只有
// editState.scrollY 一份 —— 这里曾经有个没人赋值的 scrollY 字段，每次绘制都把
// st.scrollY 覆盖回 0，滚轮一滚就被抹掉。
type editPaint struct {
	multiline     bool
	scrollToCaret bool
	showScroll    bool
}

// paintEditable 画背景 / 边框 / 文本 / 选区 / 组合串下划线 / 光标，
// 并把光标矩形缓存起来（输入法定位候选窗用）。
func paintEditable(ctx renderer.Context, n *runtime.VNode, style renderer.TextStyle, th theme.Theme, st *editState, opt editPaint) {
	if st != nil {
		st.viewH = n.H
		// 密码显示会改变布局文本，切换时必须让旧布局缓存失效。
		st.setMasked(renderer.AttrBool(n, "password"))
	}
	// 以节点上的 multiline attr 为准，和 handleEditKey 同一规则：
	// 组件类型只决定默认值。Input 加了 multiline 后必须顶对齐，
	// 否则光标在第一行、文字却垂直居中。
	if renderer.AttrBool(n, "multiline") {
		opt.multiline = true
	}
	bg := renderer.ColorFrom(th.Background)
	if bg.A == 0 {
		bg = renderer.RGB(255, 255, 255)
	}
	if renderer.ColorSet(n.Style.Background) {
		bg = renderer.ColorFrom(n.Style.Background)
	}
	border := renderer.ColorFrom(th.Separator)
	focused := runtime.IsFocused(n)
	if focused {
		border = renderer.ColorFrom(th.Button)
	}
	if !renderer.Enabled(n) {
		// 只有底从主题取，文字色不换：框里是用户自己的配置值（API 地址这类），
		// 生成期间仍要读得清，「被禁用」由底色表达就够了。
		dbg, _ := th.DisabledColors()
		bg = renderer.ColorFrom(dbg)
		// 顺手收掉焦点环：灰底 + 蓝框读起来像「聚焦着但不能用」，
		// 而边框本来就不该在不可交互时宣称焦点。
		border = renderer.ColorFrom(th.Separator)
	}
	r := n.Style.Radius
	if r <= 0 {
		r = 8
	}
	if !renderer.AttrBool(n, "transparent") {
		ctx.FillRoundedRect(n.X, n.Y, n.W, n.H, r, bg)
	}
	if !renderer.AttrBool(n, "borderless") {
		renderer.StrokeRounded(ctx, n.X, n.Y, n.W, n.H, r, 1, border)
	}

	body := st.displayText()
	placeholder := renderer.AttrString(n, "placeholder")
	fg := style.Color
	empty := body == ""
	if empty {
		body = placeholder
		fg = renderer.RGB(120, 126, 140)
		if style.Color.A > 0 {
			fg = style.Color
			fg.A = 0.5
		}
	}
	// nowrap / 单行：不按宽度折行，改为横向滚动。
	nowrap := renderer.AttrBool(n, "nowrap") || !opt.multiline
	textStyle := style
	textStyle.CodeTabSize, _ = n.Attrs["codeTabSize"].(int)
	textStyle.Color = fg
	textStyle.NoWrap = nowrap
	textStyle.Align = editorTextAlign(n)
	textStyle.Italic = renderer.AttrBool(n, "italic")
	if spacing, ok := renderer.Attr(n, "lineSpacing").(float32); ok && spacing > 0 {
		textStyle.LineSpacing = spacing
	}
	if renderer.AttrBool(n, "transparentText") {
		textStyle.Color.A = 0
	}
	// 纵向位置一律由组件自己算好（见下面 textY 那段），后端只负责从给定的
	// 起点往下画，所以这里固定顶对齐，不依赖各后端对 VAlign 的实现。
	textStyle.VAlign = renderer.AlignStart
	wrapW := n.W - 2*inputPad

	layoutW := wrapW
	if nowrap {
		layoutW = 0 // 0 表示不折行，只在硬换行处断行
	}
	lay := layoutText(ctx, st, body, layoutW, textStyle)
	if lay.fontFamily != "" {
		textStyle.FontFamily = lay.fontFamily
	}
	// 绘制行距跟光标同一格。web 按这个行高的 0.8 落基线。
	if lay != nil && lay.lineH > 0 {
		textStyle.LineSpacing = lay.lineH
	}
	if lay.sparse() {
		paintLargeEditable(ctx, n, style, th, st, lay, body, textStyle, focused, empty, fg, opt)
		return
	}

	// 滚动：多行超出可视高度时按 scrollY 偏移，并把光标滚进可视范围。
	// 偏移取自编辑状态：这样滚轮浏览的位移能保留到下一帧。
	scroll := st.scrollY
	if opt.multiline {
		// 打字 / 移动光标时把光标滚进可视范围。
		if opt.scrollToCaret && st.scrollSync {
			caretLine := lay.pointAt(st.displayCaretOffset()).line
			caretTop := float32(caretLine) * lay.lineH
			viewH := n.H - 2*inputTopPad
			if viewH > 0 {
				if caretTop-scroll < 0 {
					scroll = caretTop
				}
				if caretTop+lay.lineH-scroll > viewH {
					scroll = caretTop + lay.lineH - viewH
				}
			}
		}
		st.scrollY = scroll
		// 钳制交给公共函数：滚轮那边用的是同一个，边界一致。
		scroll = clampScrollY(st, n.H)
	}

	// 横向滚动：不换行时按 scrollX 偏移。打字 / 移动光标时把光标列滚进可视宽度，
	// 拖选浏览时不要每帧强行拉回（与多行 scrollSync 同一规则）。
	offsetX := float32(0)
	if nowrap {
		offsetX = st.scrollX
		// 单行框没有纵向跟随，但横向一样要在打字 / 粘贴后把光标露出来；
		// 否则长文本的逻辑光标在末尾，视口却一直停在开头。
		if st.scrollSync {
			cp := lay.pointAt(st.displayCaretOffset())
			end := lay.pointAtLineEnd(cp.line).x
			offsetX = revealCaretX(st, cp.x, end, wrapW)
			st.scrollSync = false
		}
		if offsetX < 0 {
			offsetX = 0
		}
		st.scrollX = offsetX
	}

	ctx.PushClip(n.X+1, n.Y+1, n.W-2, n.H-2)

	// Text, selection and caret share one origin. Compact single-line fields
	// center the full line box; multiline padding must not push it downward.
	textH := float32(lay.maxLine+1) * lay.lineH
	textY := n.Y + inputTopPad - scroll
	if !opt.multiline {
		textY = n.Y + max(float32(1), (n.H-textH)/2) - scroll
	}

	drawW := wrapW
	if nowrap && textStyle.Align == renderer.AlignStart {
		end := lay.pointAtLineEnd(0)
		if end.x+2 > drawW {
			drawW = end.x + 2
		}
	}
	drawBody := body
	drawY := textY
	drawH := n.H - 2*inputTopPad
	if !opt.multiline {
		// DirectWrite clips to this rectangle in addition to the outer border.
		drawH = max(drawH, textH)
	}
	if opt.multiline && lay.lineH > 0 && body != "" {
		startLine := int(scroll / lay.lineH)
		if startLine < 0 {
			startLine = 0
		}
		if startLine > lay.maxLine {
			startLine = lay.maxLine
		}
		visible := int((n.H-2*inputTopPad)/lay.lineH) + 2
		if visible < 2 {
			visible = 2
		}
		endLine := startLine + visible
		if endLine > lay.maxLine+1 {
			endLine = lay.maxLine + 1
		}
		startOff := lay.lineByteStart(startLine)
		endOff := len(body)
		if endLine <= lay.maxLine {
			endOff = lay.lineByteStart(endLine)
		}
		if startOff < 0 {
			startOff = 0
		}
		if endOff < startOff {
			endOff = startOff
		}
		if endOff > len(body) {
			endOff = len(body)
		}
		drawBody = body[startOff:endOff]
		drawY = n.Y + inputTopPad + float32(startLine)*lay.lineH - scroll
		drawH = n.H + lay.lineH
	}
	paintTextHighlights(ctx, n, st, lay, body, textStyle, textY, offsetX)
	if opt.multiline && !paintCodeText(ctx, n, drawBody, n.X+inputPad-offsetX, drawY, drawW, drawH, lay.lineH, textStyle) {
		drawEditorText(ctx, drawBody, n.X+inputPad-offsetX, drawY, drawW, drawH, lay.lineH, textStyle)
	} else if !opt.multiline {
		ctx.DrawText(drawBody, n.X+inputPad-offsetX, drawY, drawW, drawH, textStyle)
	}

	paintCodeLink(ctx, n, st, lay, body, textStyle, textY, offsetX)

	// 选区高亮：逐可视行画矩形。布局偏移是显示文本偏移，选区是真实值偏移，
	// 先把两端换算过去，密码全选才能覆盖所有圆点。
	if from, to, has := st.selRange(); has {
		dFrom := st.displayValueOffset(from)
		dTo := st.displayValueOffset(to)
		sel := renderer.ColorFrom(th.Button)
		sel.A = 0.30
		line := -1
		var lineFrom float32
		for _, p := range lay.points {
			if p.off < dFrom {
				continue
			}
			if p.off > dTo {
				break
			}
			if p.line != line {
				if line >= 0 {
					ctx.FillRect(n.X+inputPad+editorAlignOffset(n, lay, line)+lineFrom-offsetX, textY+float32(line)*lay.lineH,
						lay.pointAtLineEnd(line).x-lineFrom, lay.lineH, sel)
				}
				line = p.line
				lineFrom = p.x
			}
		}
		if line >= 0 {
			endX := lay.pointAt(clampCaret(body, dTo)).x
			ctx.FillRect(n.X+inputPad+editorAlignOffset(n, lay, line)+lineFrom-offsetX, textY+float32(line)*lay.lineH,
				endX-lineFrom, lay.lineH, sel)
		}
	}

	// 组合串下划线。
	if st.comp != "" {
		compAt := clampCaret(st.value, st.compAt)
		startP := lay.pointAt(st.displayValueOffset(compAt))
		endP := lay.pointAt(st.displayOffset(compAt + len(st.comp)))
		underline := renderer.ColorFrom(th.Button)
		y := textY + float32(startP.line+1)*lay.lineH - 2
		if startP.line == endP.line {
			ctx.FillRect(n.X+inputPad+editorAlignOffset(n, lay, startP.line)+startP.x, y, endP.x-startP.x, 1.5, underline)
		} else {
			ctx.FillRect(n.X+inputPad+editorAlignOffset(n, lay, startP.line)+startP.x, y, wrapW-startP.x, 1.5, underline)
			ctx.FillRect(n.X+inputPad+editorAlignOffset(n, lay, endP.line), textY+float32(endP.line+1)*lay.lineH-2, endP.x, 1.5, underline)
		}
	}

	// 光标按字形在行盒里的位置下移，不贴行顶、也不在行盒里居中。
	cp := lay.pointAt(st.displayCaretOffset())
	cx := n.X + inputPad + editorAlignOffset(n, lay, cp.line) + cp.x - offsetX
	cy, caretH := caretInLine(textY, cp.line, lay.lineH, textStyle.FontSize)
	ctx.PopClip()

	st.caretRect = [4]float32{cx, cy, caretWidth, caretH}
	st.caretOK = true

	if focused && renderer.Enabled(n) && !renderer.AttrBool(n, "readonly") && blinkVisible() {
		caretColor := style.Color
		if caretColor.A == 0 {
			caretColor = renderer.ColorFrom(th.Foreground)
		}
		if empty {
			caretColor = fg
		}
		ctx.FillRect(cx, cy, caretWidth, caretH, caretColor)
	}

	if opt.showScroll || nowrap {
		paintEditorBars(ctx, n, th, st, lay, scroll, nowrap)
	}
	notifyScroll(n, st)
}

// paintEditorBars 画竖、横滚动条，并记下内容宽供拖动换算。
func paintEditorBars(ctx renderer.Context, n *runtime.VNode, th theme.Theme, st *editState, lay *inputLayout, scroll float32, nowrap bool) {
	col := renderer.ColorFrom(th.Separator)
	width, inset := float32(3.5), float32(6)
	if th.OverlayScrollbars {
		if n.Attrs == nil {
			n.Attrs = runtime.Attrs{}
		}
		n.Attrs["overlayScrollbars"], n.Attrs["overlayScrollbarWidth"] = true, th.ScrollbarWidth
		col = scrollbarColor(n, n.ID(), false, th)
		width, inset = scrollbarThickness(n, th, false)
		if st.barDrag == 1 {
			col.A, width, inset = max(col.A, .60), max(width, 6), max(width, 6)+2
		}
	}
	contentH := float32(lay.maxLine+1)*lay.lineH + 2*inputTopPad
	if contentH > n.H+1 && (n.Tag != "input" || renderer.AttrBool(n, "multiline")) {
		barH := n.H * n.H / contentH
		if barH < 24 {
			barH = 24
		}
		track := n.H - barH
		barY := n.Y
		if contentH > n.H && track > 0 {
			barY = n.Y + track*(scroll/(contentH-n.H))
		}
		ctx.FillRoundedRect(n.X+n.W-inset, barY, width, barH, width/2, col)
	}
	if !nowrap {
		return
	}
	contentW := st.contentW
	if st.contentWFor != lay.text {
		contentW = 0
		for line := 0; line <= lay.maxLine; line++ {
			if end := lay.pointAtLineEnd(line).x; end > contentW {
				contentW = end
			}
		}
		st.contentW = contentW
		st.contentWFor = lay.text
	}
	viewW := n.W - 2*inputPad
	if contentW <= viewW+1 || viewW <= 0 {
		return
	}
	barW := viewW * viewW / contentW
	if barW < 24 {
		barW = 24
	}
	track := viewW - barW
	barX := n.X + inputPad
	if track > 0 {
		barX += track * (st.scrollX / (contentW - viewW))
	}
	if th.OverlayScrollbars {
		col = scrollbarColor(n, n.ID(), true, th)
		width, inset = scrollbarThickness(n, th, true)
		if st.barDrag == 2 {
			col.A, width, inset = max(col.A, .60), max(width, 6), max(width, 6)+2
		}
	}
	ctx.FillRoundedRect(barX, n.Y+n.H-inset, barW, width, width/2, col)
}

// caretInLine returns the caret rect inside one line box.
//
// The caret spans the full glyph body: from the ascender down past the
// baseline by the descender. Stopping at the baseline — the previous
// behaviour — left the bar noticeably shorter than the text beside it, because
// the visible ink of a 13px line starts below the line top and descenders were
// not covered at all. Windows' own caret, browser inputs and VS Code all cover
// the descender.
//
// Geometry, all relative to the line top:
//
//	ascender  = (lineH-fontSize)*0.7 + fontSize*0.75   (ink top of cap/x-height)
//	baseline  = lineH*0.8                              (DirectWrite UNIFORM)
//	descender = fontSize*caretDescender
//
// The result is clamped to the line box so a tight lineH cannot bleed the bar
// into the neighbouring row.
func caretInLine(textY float32, line int, lineH, fontSize float32) (cy, caretH float32) {
	top := textY + float32(line)*lineH
	if lineH <= 0 {
		h := fontSize
		if h < minCaretH {
			h = minCaretH
		}
		return top, h
	}
	if fontSize <= 0 {
		fontSize = lineH * 0.75
	}

	// Ink top: the gap above the glyph plus the ascender of the em box. The 0.7
	// factor matches the leading split used by the text backends.
	inset := float32(0)
	if lineH > fontSize {
		inset = (lineH - fontSize) * 0.7
	}
	baseline := lineH * 0.8
	if baseline <= inset {
		baseline = lineH
	}
	bottom := baseline + fontSize*caretDescender

	// Only raise the top when the glyph box is cramped; otherwise the caret
	// would float away from the ink it is supposed to mark.
	if h := bottom - inset; h < minCaretH && h < fontSize {
		if bottom < minCaretH {
			inset = 0
		} else {
			inset = bottom - minCaretH
		}
	}

	// Stay inside the line box so adjacent rows never get a stray bar.
	if inset < 0 {
		inset = 0
	}
	if bottom > lineH {
		bottom = lineH
	}
	if bottom <= inset {
		bottom = inset + minCaretH
		if bottom > lineH {
			bottom = lineH
			if inset > bottom-minCaretH {
				inset = bottom - minCaretH
			}
		}
	}
	return top + inset, bottom - inset
}
