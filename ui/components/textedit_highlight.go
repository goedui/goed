package components

import (
	"sort"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

// Only visit highlights intersecting visible lines, including sparse layouts.
func paintTextHighlights(ctx renderer.Context, n *runtime.VNode, st *editState, lay *inputLayout, body string, textStyle renderer.TextStyle, textY, offsetX float32) {
	ranges := n.Props.TextHighlights
	if len(ranges) == 0 || lay == nil || lay.lineH <= 0 || st.comp != "" || st.masked {
		return
	}
	first := max(0, int((n.Y-textY)/lay.lineH))
	last := min(lay.maxLine, int((n.Y+n.H-textY)/lay.lineH))
	if first > last {
		return
	}
	start := lay.lineByteStart(first)
	end := len(body)
	if last < lay.maxLine {
		end = lay.lineByteStart(last + 1)
	}
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i].To >= start })
	for ; i < len(ranges) && ranges[i].From <= end; i++ {
		h := ranges[i]
		if h.From < 0 || h.To < h.From || h.To > len(body) || h.Background.A == 0 {
			continue
		}
		for line := first; line <= last; line++ {
			lineFrom := lay.lineByteStart(line)
			lineNext := len(body)
			if line < lay.maxLine {
				lineNext = lay.lineByteStart(line + 1)
			}
			lineTo := lineNext
			if lineTo > lineFrom && body[lineTo-1] == '\n' {
				lineTo--
			}
			if h.To < lineFrom || h.From > lineTo || (h.To == lineFrom && h.From < h.To) {
				continue
			}
			from, to := max(lineFrom, h.From), min(lineTo, h.To)
			if from > to || clampCaret(body, from) != from || clampCaret(body, to) != to {
				continue
			}
			if from == to {
				if h.From == h.To {
					if line < lay.maxLine && from == lineNext {
						continue
					}
				} else if h.To <= lineTo || lineNext == lineTo {
					continue
				}
			}
			var x0, x1 float32
			if lay.sparse() {
				x0, _ = ctx.MeasureText(body[lineFrom:from], 0, textStyle)
				x1, _ = ctx.MeasureText(body[lineFrom:to], 0, textStyle)
			} else {
				x0, x1 = lay.pointAt(from).x, lay.pointAt(to).x
				if line < lay.maxLine && to == lay.lineByteStart(line+1) {
					x1 = lay.pointAtLineEnd(line).x
				}
			}
			ctx.FillRect(n.X+inputPad+x0-offsetX, textY+float32(line)*lay.lineH,
				max(2, x1-x0), lay.lineH, renderer.ColorFrom(h.Background))
		}
	}
}
