package components

import (
	"math"
	"time"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

// VirtualListOptions describes fixed-height rows. Keep row state in the owner;
// rows are created on demand and released when they leave the overscan range.
type VirtualListOptions struct {
	Count      int
	RowHeight  float32
	Overscan   int
	RenderItem func(index int) *runtime.VNode
	// Heights enables measured variable rows and is retained by the caller.
	Heights *VariableListHeights
	// OnLayout optionally records total range construction and layout cost.
	OnLayout func(time.Duration, int)
}

type virtualListState struct {
	options VirtualListOptions
	first   int
	last    int
	visible map[int]*runtime.VNode
}

// VirtualList uses the native Scroll wheel, pan and scrollbar implementation.
// RowHeight includes each row's margin; Gap and Padding belong to the list.
func VirtualList(p runtime.Props, options VirtualListOptions) *runtime.VNode {
	n := Scroll(p)
	options.Count = max(0, options.Count)
	if options.RowHeight <= 0 || math.IsNaN(float64(options.RowHeight)) || math.IsInf(float64(options.RowHeight), 0) {
		options.RowHeight = 28
	}
	if options.Overscan <= 0 {
		options.Overscan = 3
	}
	if n.Attrs == nil {
		n.Attrs = runtime.Attrs{}
	}
	n.Attrs["virtualList"] = &virtualListState{options: options}
	return n
}

func virtualListFor(n *runtime.VNode) *virtualListState {
	list, _ := n.Attrs["virtualList"].(*virtualListState)
	return list
}

func (list *virtualListState) contentHeight(n *runtime.VNode) float32 {
	count := list.options.Count
	if h := list.options.Heights; h != nil {
		h.resize(count, h.width, list.options.RowHeight)
		return 2*n.Style.Padding + h.prefix(count) + float32(max(0, count-1))*max(float32(0), n.Style.Gap)
	}
	return 2*n.Style.Padding + float32(count)*list.options.RowHeight + float32(max(0, count-1))*max(float32(0), n.Style.Gap)
}

func layoutVirtualList(ctx renderer.Context, n *runtime.VNode, list *virtualListState, style renderer.TextStyle, th theme.Theme) {
	if callback := list.options.OnLayout; callback != nil {
		started := time.Now()
		defer func() { callback(time.Since(started), len(n.Children)) }()
	}
	if list.options.Heights != nil {
		layoutVariableList(ctx, n, list, style, th)
		return
	}
	pad := n.Style.Padding
	stride := list.options.RowHeight + max(float32(0), n.Style.Gap)
	contentH := list.contentHeight(n)
	maximum := max(float32(0), contentH-n.H)
	id := scrollID(n)
	offset := max(float32(0), min(maximum, scrollGetOffset(id, false)))
	scrollSetLayout(id, false, offset, scrollExtentEntry{maxOff: maximum, view: n.H, viewH: n.H, content: contentH, contentH: contentH})
	count := list.options.Count
	first := max(0, min(count, int(math.Floor(float64((offset-pad)/stride)))-list.options.Overscan))
	last := max(first, min(count, int(math.Ceil(float64((offset+n.H-pad)/stride)))+list.options.Overscan))
	if n.H <= 0 || list.options.RenderItem == nil {
		first, last = 0, 0
	}
	if first != list.first || last != list.last {
		children := make([]*runtime.VNode, last-first)
		for index := first; index < last; index++ {
			if index >= list.first && index < list.last {
				children[index-first] = n.Children[index-list.first]
			} else {
				children[index-first] = list.options.RenderItem(index)
			}
		}
		n.Children = children
		list.first, list.last = first, last
	}
	width := max(float32(0), n.W-2*pad-scrollBarGutter(n))
	for i, child := range n.Children {
		if child == nil {
			continue
		}
		runtime.SetParent(child, n)
		margin := child.Style.Margin
		y := n.Y + pad + float32(first+i)*stride - offset
		renderer.LayoutNode(ctx, child, n.X+pad+margin, y+margin, max(float32(0), width-2*margin), max(float32(0), list.options.RowHeight-2*margin), style, th)
	}
}
