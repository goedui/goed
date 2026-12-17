package renderer

import (
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

// PaintTree 把组件渲染函数产出的 VNode 树画到 Context 上。
// 若根节点是自定义 TitleBar，则钉在窗口顶部；其余节点先布局再绘制。
func PaintTree(ctx Context, nodes []*runtime.VNode, th theme.Theme) {
	if ctx == nil {
		return
	}
	resetCullClip()
	syncMeasureOwner(ctx)
	if th.FontSize <= 0 {
		th = theme.Default
	}
	ctx.Clear(ColorFrom(th.Background))

	style := TextStyle{
		FontFamily: th.FontFamily,
		FontSize:   th.FontSize,
		Color:      ColorFrom(th.Foreground),
		Weight:     400,
	}

	y := float32(0)
	content := nodes
	if len(nodes) > 0 && isTitleBarNode(nodes[0]) {
		tb := unwrapTitleBar(nodes[0])
		if tb == nil {
			tb = nodes[0]
		}
		y = paintFrame(ctx, tb, th)
		content = nodes[1:]
	}

	layoutContent(ctx, content, y, style, th)
	paintLaidOut(ctx, content, style, th)
	paintOverlays(ctx, content, style, th)
}

// PaintScrollSurface needs a retained target and an explicitly isolated, opaque viewport.
func PaintScrollSurface(ctx Context, nodes []*runtime.VNode, n *runtime.VNode, th theme.Theme) bool {
	if n == nil || n.W <= 0 || n.H <= 0 || n.Style.Background.A < 1 {
		return false
	}
	backend, ok := ctx.(interface{ RetainsFrame() bool })
	if !ok || !backend.RetainsFrame() {
		return false
	}
	style := TextStyle{FontFamily: th.FontFamily, FontSize: th.FontSize, Color: ColorFrom(th.Foreground), Weight: 400}
	found, blocked := false, false
	var decorations []*runtime.VNode
	var visit func([]*runtime.VNode, TextStyle)
	visit = func(list []*runtime.VNode, inherited TextStyle) {
		for _, item := range list {
			if item == nil {
				continue
			}
			if item == n {
				style = inherited
				found = true
				continue
			}
			if found && (runtime.OverlayTag(item.Tag) || runtime.IsAbsolute(item)) && item.X < n.X+n.W && item.Y < n.Y+n.H && item.X+item.W > n.X && item.Y+item.H > n.Y {
				if item.Attrs["scrollDecoration"] == true {
					decorations = append(decorations, item)
					continue
				}
				blocked = true
				return
			}
			if len(item.Children) > 0 {
				visit(item.Children, applyStyle(inherited, item.Style))
			}
		}
	}
	visit(nodes, style)
	if !found || blocked {
		return false
	}
	// A nested popover is painted separately and can extend past this clip.
	runtime.Walk(n.Children, func(child *runtime.VNode) bool {
		blocked = runtime.OverlayTag(child.Tag)
		return blocked
	})
	if blocked {
		return false
	}
	resetCullClip()
	ctx.PushClip(n.X, n.Y, n.W, n.H)
	defer ctx.PopClip()
	if n.Tag == "scroll" {
		layoutNode(ctx, n, n.X, n.Y, n.W, n.H, style, th)
	}
	paintLaidOutNode(ctx, n, style, th)
	for _, item := range decorations {
		paintLaidOutNode(ctx, item, style, th)
	}
	return true
}

func paintLaidOut(ctx Context, nodes []*runtime.VNode, style TextStyle, th theme.Theme) {
	var abs, sticky []*runtime.VNode
	for _, n := range nodes {
		if runtime.IsAbsolute(n) {
			abs = append(abs, n)
			continue
		}
		// sticky 后画，盖住滚到它下面的行。
		if runtime.IsSticky(n) {
			sticky = append(sticky, n)
			continue
		}
		paintLaidOutNode(ctx, n, style, th)
	}
	for _, n := range sticky {
		paintLaidOutNode(ctx, n, style, th)
	}
	for _, n := range abs {
		paintLaidOutNode(ctx, n, style, th)
	}
}

func paintLaidOutNode(ctx Context, n *runtime.VNode, style TextStyle, th theme.Theme) {
	if n == nil || runtime.OverlayTag(n.Tag) {
		return
	}
	if !nodeInCullClip(n) {
		return
	}
	st := applyStyle(style, n.Style)
	switch n.Kind {
	case runtime.KindText:
		paintBackground(ctx, n)
		if n.Text == "" {
			return
		}
		// 文本节点自己写了 Align 才算数：盒子比文字宽时（显式宽度 / 被撑满 /
		// layoutFlow 给的整行宽），文字按它对齐；否则行为与从前完全一致。
		st.Align = TextAlign(n.Style, st.Align)
		st.VAlign = textAlign(n.Style.VAlign, st.VAlign)
		pad := n.Style.Padding
		h := n.H - 2*pad
		if h <= 0 {
			h = st.FontSize
		}
		text := n.Text
		if AttrBool(n, "ellipsis") {
			text = ellipsizeText(ctx, text, n.W-2*pad, st)
		}
		ctx.DrawText(text, n.X+pad, n.Y+pad, n.W-2*pad, h, st)

	case runtime.KindElement:
		if widget, ok := Lookup(n.Tag); ok && widget.Paint != nil {
			widget.Paint(ctx, n, st, th)
			return
		}
		paintBackground(ctx, n)
		PaintChildren(ctx, n, st, th)

	case runtime.KindComponent:
		paintBackground(ctx, n)
		PaintChildren(ctx, n, st, th)
	}
}

// ellipsizeText 把单行文本截到 maxW 内，尾部补省略号。
func ellipsizeText(ctx Context, text string, maxW float32, style TextStyle) string {
	if ctx == nil || text == "" || maxW <= 0 {
		return ""
	}
	style.NoWrap = true
	if w, _ := measureTextCached(ctx, text, 0, style); w <= maxW {
		return text
	}
	runes := []rune(text)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		w, _ := measureTextCached(ctx, string(runes[:mid])+"…", 0, style)
		if w <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		if w, _ := measureTextCached(ctx, "…", 0, style); w <= maxW {
			return "…"
		}
		return ""
	}
	return string(runes[:lo]) + "…"
}

func paintOverlays(ctx Context, nodes []*runtime.VNode, style TextStyle, th theme.Theme) {
	runtime.Walk(nodes, func(n *runtime.VNode) bool {
		if n == nil || !runtime.OverlayTag(n.Tag) {
			return false
		}
		st := applyStyle(style, n.Style)
		if widget, ok := Lookup(n.Tag); ok && widget.Paint != nil {
			widget.Paint(ctx, n, st, th)
			return false
		}
		paintBackground(ctx, n)
		paintLaidOut(ctx, n.Children, st, th)
		return false
	})
}
