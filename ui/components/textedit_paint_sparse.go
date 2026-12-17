package components

import (
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

// paintSparseSelection 给大文档的可视行画选区。普通布局按 points 逐行画，
// 稀疏布局没有 points，全选会选中但屏幕上没有高亮。
func paintSparseSelection(ctx renderer.Context, n *runtime.VNode, th theme.Theme, st *editState, lay *inputLayout, body string, textStyle renderer.TextStyle, startLine, endLine int, offsetX, scroll float32) {
	from, to, has := st.selRange()
	if !has || lay == nil || lay.lineH <= 0 {
		return
	}
	// body 是显示文本，选区端点是真实值偏移，先换算。
	from = st.displayValueOffset(from)
	to = st.displayValueOffset(to)
	sel := renderer.ColorFrom(th.Button)
	sel.A = 0.30
	lineH := lay.lineH
	for line := startLine; line < endLine; line++ {
		lineFrom := lay.lineStart(line)
		lineTo := lay.lineEnd(line)
		if lineTo > lineFrom && lineTo <= len(body) && body[lineTo-1] == '\n' {
			lineTo--
		}
		if lineTo < from || lineFrom > to {
			continue
		}
		segFrom := lineFrom
		if from > segFrom {
			segFrom = from
		}
		segTo := lineTo
		if to < segTo {
			segTo = to
		}
		if segFrom >= segTo && lineTo < to {
			continue
		}
		x0, _ := ctx.MeasureText(body[lineFrom:segFrom], 0, textStyle)
		x1, _ := ctx.MeasureText(body[lineFrom:segTo], 0, textStyle)
		if x1 < x0 {
			x1 = x0
		}
		w := x1 - x0
		if w < 2 && lineTo <= to {
			w = 8
		}
		y := n.Y + inputTopPad + float32(line)*lineH - scroll
		ctx.FillRect(n.X+inputPad+x0-offsetX, y, w, lineH, sel)
	}
}

// notifyScroll 滚动偏移真正变了才回调 onScroll(y)。
// 绘制是滚动偏移的必经之路——滚轮、光标跟随、SetTextareaScrollY 最后都要画
// 一帧——所以挂在绘制出口就能覆盖全部滚动来源，调用方不必各自记得通知。
func notifyScroll(n *runtime.VNode, st *editState) {
	if st == nil || st.scrollY == st.notifiedScrollY {
		return
	}
	st.notifiedScrollY = st.scrollY
	if fn := onFloat(n, "onScroll"); fn != nil {
		fn(st.scrollY)
	}
}

func paintLargeEditable(ctx renderer.Context, n *runtime.VNode, style renderer.TextStyle, th theme.Theme, st *editState, lay *inputLayout, body string, textStyle renderer.TextStyle, focused, empty bool, fg renderer.Color, opt editPaint) {
	// 打字 / 移动光标 / 翻页时把光标滚进可视范围——与 paintEditable 同一规则。
	// 大文档走 sparse 落到这里，此前这半边没人做跟随：PageUp/PageDown 光标
	// 翻页了，视图却纹丝不动，看起来就像「编辑区翻页没生效」。
	scroll := st.scrollY
	if opt.multiline && opt.scrollToCaret && st.scrollSync {
		caret := clampCaret(body, st.displayCaretOffset())
		caretTop := float32(lay.lineForOffset(caret)) * lay.lineH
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
	scroll = clampScrollY(st, n.H)
	lineH := lay.lineH
	if lineH <= 0 {
		lineH = 18
	}
	startLine := int(scroll / lineH)
	if startLine < 0 {
		startLine = 0
	}
	if startLine > lay.maxLine {
		startLine = lay.maxLine
	}
	visibleLines := int((n.H-2*inputTopPad)/lineH) + 2
	if visibleLines < 2 {
		visibleLines = 2
	}
	endLine := startLine + visibleLines
	if endLine > lay.maxLine+1 {
		endLine = lay.maxLine + 1
	}
	start := lay.lineStart(startLine)
	end := len(body)
	if endLine <= lay.maxLine {
		end = lay.lineStart(endLine)
	}
	if start > len(body) {
		start = len(body)
	}
	if end < start || end > len(body) {
		end = len(body)
	}

	offsetX := st.scrollX
	if opt.scrollToCaret && st.scrollSync {
		caret := clampCaret(body, st.displayCaretOffset())
		line := lay.lineForOffset(caret)
		startOff := lay.lineStart(line)
		if startOff > caret {
			startOff = caret
		}
		caretX, _ := ctx.MeasureText(body[startOff:caret], 0, textStyle)
		endX, _ := ctx.MeasureText(body[startOff:lay.lineEnd(line)], 0, textStyle)
		offsetX = revealCaretX(st, caretX, endX, n.W-2*inputPad)
		st.scrollX = offsetX
		st.scrollSync = false
	}
	textY := n.Y + inputTopPad + float32(startLine)*lineH - scroll
	ctx.PushClip(n.X+1, n.Y+1, n.W-2, n.H-2)
	paintTextHighlights(ctx, n, st, lay, body, textStyle, n.Y+inputTopPad-scroll, offsetX)
	if !paintCodeText(ctx, n, body[start:end], n.X+inputPad-offsetX, textY, n.W-2*inputPad, n.H+lineH, lineH, textStyle) {
		drawEditorText(ctx, body[start:end], n.X+inputPad-offsetX, textY, n.W-2*inputPad, n.H+lineH, lineH, textStyle)
	}
	paintCodeLink(ctx, n, st, lay, body, textStyle, n.Y+inputTopPad-scroll, offsetX)
	paintSparseSelection(ctx, n, th, st, lay, body, textStyle, startLine, endLine, offsetX, scroll)

	caret := clampCaret(body, st.displayCaretOffset())
	caretLine := lay.lineForOffset(caret)
	caretStart := lay.lineStart(caretLine)
	if caretStart > caret {
		caretStart = caret
	}
	caretX, _ := ctx.MeasureText(body[caretStart:caret], 0, textStyle)
	cx := n.X + inputPad + caretX - offsetX
	cy, caretH := caretInLine(n.Y+inputTopPad-scroll, caretLine, lineH, textStyle.FontSize)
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
	ctx.PopClip()

	paintEditorBars(ctx, n, th, st, lay, scroll, true)
	notifyScroll(n, st)
}
