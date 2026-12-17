package runtime

// OverlayTag 报告该标签是否是浮层（popover / dialog / ctxmenu）。
// 浮层在绘制和命中时后处理，这样菜单栏内部的下拉不会被后面的编辑区盖住。
//
// ctxmenu（右键面板）也是浮层，但它比另外两个多一层身份：它自带一张**铺满画布
// 的无色遮罩**，点空白处就关。之所以要做成浮层而不是普通子节点，就是为了让
// 「点面板外面」这件事有人接 —— 不然得让 app 层额外通知「刚才那一下点在了空处」，
// 而 app 层并不知道谁开着菜单。
func OverlayTag(tag string) bool {
	return tag == "popover" || tag == "dialog" || tag == "ctxmenu" ||
		tag == "tooltip" || tag == "itemmenu"
}

// Hit 是布局后的可点击区域，坐标单位 DIP。
type Hit struct {
	X, Y, W, H float32
	OnClick    func()
	OnEnter    func()
	OnLeave    func()
	clips      []hitClip
	node       *VNode
}

func (h Hit) Contains(x, y float32) bool {
	if x < h.X || y < h.Y || x >= h.X+h.W || y >= h.Y+h.H {
		return false
	}
	return pointInClips(h.clips, x, y)
}

// CollectHits 深度优先收集带 onClick 的节点。后收集的在上层，命中时从后往前找。
// 浮层整棵子树追加在最后，保证下拉 / 对话框盖住下层内容。
func CollectHits(nodes []*VNode) []Hit {
	return collectHits(nodes, hitTarget)
}

func collectHits(nodes []*VNode, target func(*VNode) bool) []Hit {
	var base, overlay []Hit
	collectHitsClipped(nodes, &base, &overlay, nil, target)
	return append(base, overlay...)
}

func collectHitsClipped(nodes []*VNode, base, overlay *[]Hit, clips []hitClip, target func(*VNode) bool) {
	// 绝对定位节点延后到本层普通节点之后处理；延后的节点必须交给「单节点访问器」，
	// 不能再喂回本函数——否则它们会被再次延后，无限递归（书签栏崩溃根因）。
	var abs []*VNode
	for _, n := range nodes {
		if n == nil {
			continue
		}
		// sticky 跟 absolute 一样延后命中：钉在视口上时要盖住下面滚上来的行。
		if IsAbsolute(n) || IsSticky(n) {
			abs = append(abs, n)
			continue
		}
		visitHitClipped(n, base, overlay, clips, target)
	}
	for _, n := range abs {
		visitHitClipped(n, base, overlay, clips, target)
	}
}

// visitHitClipped 处理单个节点：收集自身 hit，再递归其孩子。
func visitHitClipped(n *VNode, base, overlay *[]Hit, clips []hitClip, target func(*VNode) bool) {
	if OverlayTag(n.Tag) {
		// Nested popovers paint above the entire dialog, including later siblings.
		var nested []Hit
		collectHitSubtree(n, overlay, &nested, nil, target)
		*overlay = append(*overlay, nested...)
		return
	}
	collectHitSubtree(n, base, overlay, clips, target)
}

func collectHitSubtree(n *VNode, base, overlay *[]Hit, clips []hitClip, target func(*VNode) bool) {
	if target(n) {
		*base = append(*base, hitOf(n, clips))
	}
	next := clips
	if OverflowClips(n.Style, true) || OverflowClips(n.Style, false) {
		next = make([]hitClip, len(clips)+1)
		copy(next, clips)
		next[len(clips)] = hitClip{n.X, n.Y, n.X + n.W, n.Y + n.H}
	}
	if len(n.Children) > 0 {
		collectHitsClipped(n.Children, base, overlay, next, target)
	}
}

func hitTarget(n *VNode) bool {
	return n != nil && n.W > 0 && n.H > 0 && attrEnabled(n) &&
		(n.OnClick != nil || n.OnEnter != nil || n.OnLeave != nil || n.Attrs["onPointerMove"] != nil)
}

func hitOf(n *VNode, clips []hitClip) Hit {
	return Hit{
		X: n.X, Y: n.Y, W: n.W, H: n.H,
		OnClick: n.OnClick, OnEnter: n.OnEnter, OnLeave: n.OnLeave,
		// Clip chains are immutable; siblings can share them until the next collection.
		clips: clips, node: n,
	}
}

// DispatchHover 在指针进出某个区域时各调用一次，对应 onMouseEnter / onMouseLeave。
func DispatchHover(hits []Hit, x1, y1, x2, y2 float32) {
	a := hoverIndex(hits, x1, y1)
	b := hoverIndex(hits, x2, y2)
	if a == b {
		return
	}
	if a >= 0 && hits[a].OnLeave != nil {
		hits[a].OnLeave()
	}
	if b >= 0 && hits[b].OnEnter != nil {
		hits[b].OnEnter()
	}
}

func attrEnabled(n *VNode) bool {
	if n == nil || n.Attrs == nil {
		return true
	}
	if v, ok := n.Attrs["enabled"].(bool); ok {
		return v
	}
	if v, ok := n.Attrs["disabled"].(bool); ok {
		return !v
	}
	return true
}

// HitNode 返回最上层包含 (x,y) 的可交互节点（OnClick / onPointerDown / onContextMenu）。
func HitNode(nodes []*VNode, x, y float32) *VNode {
	var overlays []*VNode
	Walk(nodes, func(n *VNode) bool {
		if n != nil && OverlayTag(n.Tag) {
			overlays = append(overlays, n)
		}
		return false
	})
	for i := len(overlays) - 1; i >= 0; i-- {
		if n := hitNodeWalk([]*VNode{overlays[i]}, x, y); n != nil {
			return n
		}
	}
	return hitNodeWalk(nodes, x, y)
}

func hitNodeWalk(nodes []*VNode, x, y float32) *VNode {
	var found *VNode
	var clips []hitClip
	var visit func(n *VNode)
	var walk func(list []*VNode)
	// walk 只负责延后绝对节点，visit 处理单节点；绝对节点不再进 walk，避免无限递归。
	walk = func(list []*VNode) {
		var abs []*VNode
		for _, n := range list {
			if n == nil {
				continue
			}
			if IsAbsolute(n) || IsSticky(n) {
				abs = append(abs, n)
				continue
			}
			visit(n)
		}
		for _, n := range abs {
			visit(n)
		}
	}
	visit = func(n *VNode) {
		if n.W <= 0 || n.H <= 0 || !attrEnabled(n) {
			return
		}
		if OverlayTag(n.Tag) && (len(nodes) == 0 || n != nodes[0]) {
			return
		}
		if x < n.X || y < n.Y || x >= n.X+n.W || y >= n.Y+n.H {
			return
		}
		if !pointInClips(clips, x, y) {
			return
		}
		if n.OnClick != nil {
			found = n
		}
		if n.Attrs != nil {
			if _, ok := n.Attrs["onPointerDown"].(func()); ok {
				found = n
			} else if _, ok := n.Attrs["onMiddlePointer"].(func(float32, float32)); ok {
				found = n
			} else if _, ok := n.Attrs["onContextMenu"].(func(float32, float32)); ok {
				found = n
			}
		}
		pushed := false
		if OverflowClips(n.Style, true) || OverflowClips(n.Style, false) {
			clips = append(clips, hitClip{n.X, n.Y, n.X + n.W, n.Y + n.H})
			pushed = true
		}
		if len(n.Children) > 0 {
			walk(n.Children)
		}
		if pushed {
			clips = clips[:len(clips)-1]
		}
	}
	walk(nodes)
	return found
}

type hitClip struct{ x0, y0, x1, y1 float32 }

func pointInClips(clips []hitClip, x, y float32) bool {
	for _, c := range clips {
		if x < c.x0 || y < c.y0 || x >= c.x1 || y >= c.y1 {
			return false
		}
	}
	return true
}

// HitTest 返回最上层包含 (x,y) 的点击回调。
func HitTest(hits []Hit, x, y float32) func() {
	for i := len(hits) - 1; i >= 0; i-- {
		if hits[i].Contains(x, y) {
			return hits[i].OnClick
		}
	}
	return nil
}

// ClosePopoversOutside closes open popovers when a click lands outside their
// laid-out panel. The caller should invoke this before dispatching the click
// target so a trigger can use its rendered open state to toggle predictably.
func ClosePopoversOutside(nodes []*VNode, x, y float32) bool {
	closed := false
	var visit func([]*VNode, bool)
	visit = func(list []*VNode, inContextMenu bool) {
		for _, n := range list {
			if n == nil {
				continue
			}
			insideContextMenu := inContextMenu || n.Tag == "ctxmenu"
			if n.Tag == "popover" && !insideContextMenu && n.W > 0 && n.H > 0 &&
				(x < n.X || x >= n.X+n.W || y < n.Y || y >= n.Y+n.H) && n.Attrs != nil {
				if fn, ok := n.Attrs["onClose"].(func()); ok && fn != nil {
					fn()
					closed = true
				}
			}
			visit(n.Children, insideContextMenu)
		}
	}
	visit(nodes, false)
	return closed
}

// HoverChanged 报告指针是否进入或离开了可点击区域。
// 用于按需重绘：只有 hover 目标变化时才重画按钮高亮。
func HoverChanged(hits []Hit, x1, y1, x2, y2 float32) bool {
	return hoverIndex(hits, x1, y1) != hoverIndex(hits, x2, y2)
}

func hoverIndex(hits []Hit, x, y float32) int {
	for i := len(hits) - 1; i >= 0; i-- {
		if hits[i].Contains(x, y) {
			return i
		}
	}
	return -1
}
