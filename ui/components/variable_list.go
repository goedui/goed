package components

import (
	"sort"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

// VariableListHeights belongs to one list owner. It retains heights, never rows.
// Reset the owner when the data set or typography changes.
type VariableListHeights struct {
	heights  []float32
	tree     []float32
	width    float32
	estimate float32
}

func (h *VariableListHeights) resize(count int, width, estimate float32) {
	if estimate <= 0 {
		estimate = 60
	}
	if width != h.width || count < len(h.heights) || estimate != h.estimate {
		h.heights, h.tree = nil, nil
	}
	h.width, h.estimate = width, estimate
	if len(h.heights) == count {
		return
	}
	old := h.heights
	h.heights = make([]float32, count)
	copy(h.heights, old)
	for i := len(old); i < count; i++ {
		h.heights[i] = estimate
	}
	h.tree = make([]float32, count+1)
	for i, v := range h.heights {
		for j := i + 1; j < len(h.tree); j += j & -j {
			h.tree[j] += v
		}
	}
}

func (h *VariableListHeights) prefix(end int) float32 {
	var sum float32
	for ; end > 0; end -= end & -end {
		sum += h.tree[end]
	}
	return sum
}

func (h *VariableListHeights) set(index int, value float32) {
	delta := value - h.heights[index]
	h.heights[index] = value
	for j := index + 1; j < len(h.tree); j += j & -j {
		h.tree[j] += delta
	}
}

func (h *VariableListHeights) indexAt(y, gap float32) int {
	return sort.Search(len(h.heights), func(i int) bool {
		return h.prefix(i+1)+float32(i)*gap > y
	})
}

func layoutVariableList(ctx renderer.Context, n *runtime.VNode, list *virtualListState, style renderer.TextStyle, th theme.Theme) {
	o := list.options
	h := o.Heights
	pad, gap := n.Style.Padding, max(float32(0), n.Style.Gap)
	width := max(float32(0), n.W-2*pad-scrollBarGutter(n))
	previousOffset := scrollGetOffset(scrollID(n), false)
	if width != h.width && len(h.heights) > 0 {
		oldAnchor := h.indexAt(max(float32(0), previousOffset-pad), gap)
		within := previousOffset - h.prefix(oldAnchor) - float32(oldAnchor)*gap
		h.resize(o.Count, width, o.RowHeight)
		scrollSetOffset(scrollID(n), false, h.prefix(min(oldAnchor, o.Count))+float32(min(oldAnchor, o.Count))*gap+within)
		list.visible = nil
	} else {
		h.resize(o.Count, width, o.RowHeight)
	}
	content := func() float32 { return 2*pad + h.prefix(o.Count) + float32(max(0, o.Count-1))*gap }
	id := scrollID(n)
	offset := scrollGetOffset(id, false)
	oldMax := max(float32(0), content()-n.H)
	bottom := offset >= oldMax-1
	offset = min(max(float32(0), offset), oldMax)
	anchor := h.indexAt(max(float32(0), offset-pad), gap)
	anchorY := h.prefix(anchor) + float32(anchor)*gap
	rows := list.visible
	if rows == nil {
		rows = make(map[int]*runtime.VNode)
	}
	if n.H > 0 && o.RenderItem != nil {
		// Re-evaluate the range after measurements replace estimates.
		for pass := 0; pass < 3; pass++ {
			first := max(0, h.indexAt(max(float32(0), offset-pad), gap)-o.Overscan)
			last := min(o.Count, h.indexAt(offset+n.H-pad, gap)+o.Overscan+1)
			for i := first; i < last; i++ {
				if _, ok := rows[i]; ok {
					continue
				}
				row := o.RenderItem(i)
				rows[i] = row
				var height float32
				if row != nil {
					_, height = renderer.MeasureNode(ctx, row, max(float32(0), width-2*row.Style.Margin), 0, style, th)
					height += 2 * row.Style.Margin
				}
				h.set(i, max(float32(1), height))
			}
			if bottom {
				offset = max(float32(0), content()-n.H)
			} else {
				offset += h.prefix(anchor) + float32(anchor)*gap - anchorY
				anchorY = h.prefix(anchor) + float32(anchor)*gap
			}
		}
	}
	maximum := max(float32(0), content()-n.H)
	offset = min(max(float32(0), offset), maximum)
	scrollSetLayout(id, false, offset, scrollExtentEntry{maxOff: maximum, view: n.H, viewH: n.H, content: content(), contentH: content()})
	first := max(0, h.indexAt(max(float32(0), offset-pad), gap)-o.Overscan)
	last := min(o.Count, h.indexAt(offset+n.H-pad, gap)+o.Overscan+1)
	n.Children = make([]*runtime.VNode, 0, last-first)
	visible := make(map[int]*runtime.VNode, last-first)
	for i := first; i < last; i++ {
		row, ok := rows[i]
		if !ok {
			continue
		}
		visible[i] = row
		if row == nil {
			continue
		}
		runtime.SetParent(row, n)
		m := row.Style.Margin
		y := n.Y + pad + h.prefix(i) + float32(i)*gap - offset
		renderer.LayoutNode(ctx, row, n.X+pad+m, y+m, max(float32(0), width-2*m), max(float32(0), h.heights[i]-2*m), style, th)
		n.Children = append(n.Children, row)
	}
	list.visible = visible
}
