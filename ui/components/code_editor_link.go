package components

import (
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

// Paint from the current pointer and modifiers so pressing Ctrl with a stationary mouse works.
func paintCodeLink(ctx renderer.Context, n *runtime.VNode, st *editState, lay *inputLayout, body string, style renderer.TextStyle, textY, offsetX float32) {
	resolve, ok := n.Attrs["codeDefinitionRange"].(func(int) (int, int))
	ctrl, _, alt := runtime.KeyModifiers()
	if !ok || !ctrl || alt || renderer.PointerDown() || st.comp != "" || st.masked || lay == nil {
		return
	}
	x, y := renderer.PointerPos()
	if runtime.HitNode(renderer.LayoutRoot(), x, y) != n {
		return
	}
	offset, hit := TextOffsetAt(n, x, y)
	if !hit {
		return
	}
	from, to := resolve(offset)
	if from < 0 || to <= from || to > len(body) || clampCaret(body, from) != from || clampCaret(body, to) != to {
		return
	}
	color, _ := n.Attrs["codeDefinitionColor"].(runtime.Color)
	if color.A == 0 {
		color = runtime.RGB(88, 157, 246)
	}
	first := max(0, int((n.Y-textY)/lay.lineH))
	last := min(lay.maxLine, int((n.Y+n.H-textY)/lay.lineH))
	for line := first; line <= last; line++ {
		start, end := lay.lineByteStart(line), len(body)
		if line < lay.maxLine {
			end = lay.lineByteStart(line + 1)
		}
		if end > start && body[end-1] == '\n' {
			end--
		}
		lo, hi := max(from, start), min(to, end)
		if hi <= lo {
			continue
		}
		var x0, x1 float32
		if lay.sparse() {
			x0, _ = ctx.MeasureText(body[start:lo], 0, style)
			x1, _ = ctx.MeasureText(body[start:hi], 0, style)
		} else {
			x0, x1 = lay.pointAt(lo).x, lay.pointAt(hi).x
			if line < lay.maxLine && hi == lay.lineByteStart(line+1) {
				x1 = lay.pointAtLineEnd(line).x
			}
		}
		left := n.X + inputPad + editorAlignOffset(n, lay, line) + x0 - offsetX
		ctx.FillRect(left, textY+float32(line+1)*lay.lineH-2, max(1, x1-x0), 1.5, renderer.ColorFrom(color))
	}
}
