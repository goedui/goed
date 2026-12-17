package runtime

import (
	"strings"
	"testing"
)

func TestHitTestTopmostOnClick(t *testing.T) {
	var hit string
	a := H("button", Props{OnClick: func() { hit = "a" }})
	a.X, a.Y, a.W, a.H = 0, 0, 100, 40
	b := H("button", Props{OnClick: func() { hit = "b" }})
	b.X, b.Y, b.W, b.H = 20, 10, 40, 20
	hits := CollectHits([]*VNode{a, b})
	fn := HitTest(hits, 30, 15)
	if fn == nil {
		t.Fatal("应命中上层按钮")
	}
	fn()
	if hit != "b" {
		t.Fatalf("期望 b，得到 %q", hit)
	}
	if HitTest(hits, 200, 200) != nil {
		t.Fatal("空白处不应命中")
	}
}

func TestNestedPopoverAboveLaterDialogControl(t *testing.T) {
	var result string
	option := H("button", Props{OnClick: func() { result = "option" }})
	under := H("button", Props{OnClick: func() { result = "under" }})
	menu := H("popover", option)
	dialog := H("dialog", H("select", menu), under)
	for _, n := range []*VNode{option, under, menu, dialog} {
		n.W, n.H = 80, 40
	}
	tree := []*VNode{dialog}
	if HitNode(tree, 10, 10) != option {
		t.Fatal("pointer missed menu")
	}
	fn := HitTest(CollectHits(tree), 10, 10)
	if fn == nil {
		t.Fatal("no click target")
	}
	fn()
	if result != "option" {
		t.Fatal("menu click reached underlying control")
	}
}

func TestHitNodePrefersTopmostPointerDown(t *testing.T) {
	a := H("input", Props{OnPointerDown: func() {}})
	a.X, a.Y, a.W, a.H = 0, 0, 100, 40
	b := H("input", Props{OnPointerDown: func() {}})
	b.X, b.Y, b.W, b.H = 20, 10, 40, 20
	if got := HitNode([]*VNode{a, b}, 30, 15); got != b {
		t.Fatal("应命中上层带 onPointerDown 的节点")
	}
	if HitNode([]*VNode{a, b}, 200, 200) != nil {
		t.Fatal("空白处不应命中")
	}
	btn := H("button", Props{OnClick: func() {}})
	btn.X, btn.Y, btn.W, btn.H = 20, 10, 40, 20
	if got := HitNode([]*VNode{a, btn}, 30, 15); got != btn {
		t.Fatal("上层按钮应盖住下层输入框")
	}
}

func TestClosePopoversOutside(t *testing.T) {
	closed := 0
	popover := H("popover", Props{OnClose: func() { closed++ }})
	popover.X, popover.Y, popover.W, popover.H = 100, 80, 160, 120
	root := H("layer", Props{Style: Style{Flex: 1}}, popover)

	if ClosePopoversOutside([]*VNode{root}, 120, 100) || closed != 0 {
		t.Fatalf("click inside popover should keep it open, closed=%d", closed)
	}
	if !ClosePopoversOutside([]*VNode{root}, 20, 20) || closed != 1 {
		t.Fatalf("outside click should close popover once, closed=%d", closed)
	}
}

func TestClosePopoversOutsideClosesAllOutsidePanels(t *testing.T) {
	closed := 0
	first := H("popover", Props{OnClose: func() { closed++ }})
	first.X, first.Y, first.W, first.H = 20, 20, 100, 100
	second := H("popover", Props{OnClose: func() { closed++ }})
	second.X, second.Y, second.W, second.H = 200, 20, 100, 100
	if !ClosePopoversOutside([]*VNode{first, second}, 60, 60) || closed != 1 {
		t.Fatalf("clicking one panel should close only the other, closed=%d", closed)
	}
}

func TestDispatchHoverEnterLeaveOnce(t *testing.T) {
	var log []string
	hits := []Hit{{
		X: 10, Y: 10, W: 20, H: 20,
		OnEnter: func() { log = append(log, "enter") },
		OnLeave: func() { log = append(log, "leave") },
	}}
	DispatchHover(hits, 0, 0, 12, 12)
	DispatchHover(hits, 12, 12, 15, 15)
	DispatchHover(hits, 15, 15, 0, 0)
	if strings.Join(log, ",") != "enter,leave" {
		t.Fatalf("hover %v", log)
	}
}

func TestHoverStateLeavesRemovedTarget(t *testing.T) {
	var log []string
	button := func(id string, x float32) *VNode {
		n := H("button", Props{
			ID:           id,
			OnMouseEnter: func() { log = append(log, "enter "+id) },
			OnMouseLeave: func() { log = append(log, "leave "+id) },
		})
		n.X, n.Y, n.W, n.H = x, 10, 20, 20
		return n
	}
	var hover HoverState
	hover.Update(CollectHits([]*VNode{button("old", 10)}), 15, 15)
	hover.Update(CollectHits([]*VNode{button("old", 12)}), 15, 15)
	hover.Update(CollectHits([]*VNode{button("new", 50)}), 15, 15)
	hover.Update(CollectHits([]*VNode{button("new", 50)}), 55, 15)
	hover.Update(CollectHits([]*VNode{button("new", 50)}), -1, -1)
	if got := strings.Join(log, ","); got != "enter old,leave old,enter new,leave new" {
		t.Fatalf("unexpected hover transitions: %s", got)
	}
}

func TestCollectHitsAbsoluteDoesNotRecurse(t *testing.T) {
	var hit string
	abs := H("button", Props{
		OnClick: func() { hit = "abs" },
		Style:   Style{Position: PositionAbsolute, Width: 16, Height: 16},
	})
	abs.X, abs.Y, abs.W, abs.H = 80, 4, 16, 16
	box := H("box", Props{Style: Style{Position: PositionRelative, Width: 100, Height: 40}}, abs)
	box.X, box.Y, box.W, box.H = 0, 0, 100, 40
	hits := CollectHits([]*VNode{box})
	fn := HitTest(hits, 84, 8)
	if fn == nil {
		t.Fatal("应命中绝对定位按钮")
	}
	fn()
	if hit != "abs" {
		t.Fatalf("期望 abs，得到 %q", hit)
	}
	if got := HitNode([]*VNode{box}, 84, 8); got != abs {
		t.Fatal("HitNode 应命中绝对定位按钮")
	}
}

func TestHoverChangedOnlyWhenTargetMoves(t *testing.T) {
	a := H("button", Props{OnClick: func() {}})
	a.X, a.Y, a.W, a.H = 0, 0, 40, 20
	b := H("button", Props{OnClick: func() {}})
	b.X, b.Y, b.W, b.H = 50, 0, 40, 20
	hits := CollectHits([]*VNode{a, b})
	if HoverChanged(hits, 10, 10, 20, 10) {
		t.Fatal("同一按钮内移动不应触发 hover 变化")
	}
	if !HoverChanged(hits, 10, 10, 60, 10) {
		t.Fatal("跨按钮移动应触发 hover 变化")
	}
	if !HoverChanged(hits, 10, 10, 200, 200) {
		t.Fatal("离开可点击区域应触发 hover 变化")
	}
	if HoverChanged(hits, 200, 200, 300, 300) {
		t.Fatal("空白处移动不应触发 hover 变化")
	}
}

// TestCollectHitsAbsoluteNoRecurse 防止书签栏崩溃回归：
// 绝对定位节点被延后处理后，不得再次进入延后逻辑，否则无限递归爆栈。
func TestCollectHitsAbsoluteNoRecurse(t *testing.T) {
	inner := H("button", Props{OnClick: func() {}})
	inner.X, inner.Y, inner.W, inner.H = 10, 10, 20, 20
	ov := H("div", Props{OnClick: func() {}})
	ov.Style.Position = PositionAbsolute
	ov.X, ov.Y, ov.W, ov.H = 0, 0, 100, 100
	ov.Children = []*VNode{inner}
	root := H("div")
	root.X, root.Y, root.W, root.H = 0, 0, 200, 200
	root.Children = []*VNode{ov}

	hits := CollectHits([]*VNode{root})
	if len(hits) != 2 {
		t.Fatalf("期望 2 个 hit（外层+内层），得到 %d", len(hits))
	}
	if HitTest(hits, 15, 15) == nil {
		t.Fatal("内层按钮应可命中")
	}
	if got := HitNode([]*VNode{root}, 15, 15); got != inner {
		t.Fatal("最内层节点应胜出")
	}
}
