package runtime

import "testing"

func cursorBox(tag string, p Props, children ...*VNode) *VNode {
	n := H(tag, p)
	n.Children = children
	n.X, n.Y, n.W, n.H = 10, 10, 100, 40
	return n
}

func TestButtonCursor(t *testing.T) {
	for _, tt := range []struct {
		name  string
		p     Props
		attrs Attrs
		want  bool
	}{
		{name: "without handler", want: true},
		{name: "clickable", p: Props{OnClick: func() {}}, want: true},
		{name: "disabled", p: Props{Disabled: true}},
		{name: "enabled false", attrs: Attrs{"enabled": false}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n := cursorBox("button", tt.p)
			for key, value := range tt.attrs {
				n.Attrs[key] = value
			}
			hits := CollectCursorHits([]*VNode{n})
			if got := HandCursor(hits, 20, 20); got != tt.want {
				t.Fatalf("hand cursor = %v, want %v", got, tt.want)
			}
			for _, pt := range [][2]float32{{-1, -1}, {0, 0}, {110, 20}, {20, 50}} {
				if HandCursor(hits, pt[0], pt[1]) {
					t.Fatalf("hand cursor outside button at %v", pt)
				}
			}
		})
	}
}

func TestCursorOcclusion(t *testing.T) {
	button := cursorBox("button", Props{})
	for _, top := range []*VNode{
		cursorBox("button", Props{Disabled: true}),
		cursorBox("input", Props{OnPointerDown: func() {}}),
		cursorBox("div", Props{OnClick: func() {}}),
		cursorBox("popover", Props{}),
		cursorBox("dialog", Props{}),
	} {
		t.Run(top.Tag, func(t *testing.T) {
			if HandCursor(CollectCursorHits([]*VNode{button, top}), 20, 20) {
				t.Fatal("covered button must not set the cursor")
			}
		})
	}
	panel := cursorBox("popover", Props{}, button)
	if !HandCursor(CollectCursorHits([]*VNode{panel}), 20, 20) {
		t.Fatal("button inside overlay should use the hand cursor")
	}
	// Overlay panels remain above later ordinary siblings.
	if HandCursor(CollectCursorHits([]*VNode{cursorBox("popover", Props{}), button}), 20, 20) {
		t.Fatal("overlay order should match painting")
	}
}

func TestTextCursorFollowsTopmostControl(t *testing.T) {
	for _, tag := range []string{"input", "textarea", "canvas"} {
		n := cursorBox(tag, Props{})
		if tag == "canvas" {
			n.Attrs["onTextInput"] = func(string) bool { return true }
		}
		tree := []*VNode{n}
		n.Attrs["readonly"] = true
		if CursorAt(CollectCursorHits(tree), 20, 20) != CursorText {
			t.Fatalf("%s: expected I-beam before focus", tag)
		}
		n.Attrs["disabled"] = true
		if CursorAt(CollectCursorHits(tree), 20, 20) != CursorArrow {
			t.Fatalf("%s: disabled", tag)
		}
		delete(n.Attrs, "disabled")
		for _, cover := range []string{"dialog", "popover"} {
			if CursorAt(CollectCursorHits([]*VNode{n, cursorBox(cover, Props{})}), 20, 20) != CursorArrow {
				t.Fatalf("%s through %s", tag, cover)
			}
		}
	}
}

func TestCursorClippingAndPositionedOrder(t *testing.T) {
	button := cursorBox("button", Props{})
	parent := cursorBox("div", Props{Style: Style{Overflow: OverflowHidden}}, button)
	parent.W = 30
	hits := CollectCursorHits([]*VNode{parent})
	if !HandCursor(hits, 20, 20) || HandCursor(hits, 60, 20) {
		t.Fatal("cursor must respect the parent's clip")
	}
	for _, position := range []string{"absolute", "sticky"} {
		button.Style.Position = position
		top := cursorBox("input", Props{OnPointerDown: func() {}})
		if !HandCursor(CollectCursorHits([]*VNode{button, top}), 20, 20) {
			t.Fatalf("%s button should be above an ordinary sibling", position)
		}
	}
}

func TestCursorRefreshPreservesHoverCallbacks(t *testing.T) {
	enter, leave, click := 0, 0, 0
	button := cursorBox("button", Props{
		OnMouseEnter: func() { enter++ }, OnMouseLeave: func() { leave++ },
		OnClick: func() { click++ },
	})
	var hover HoverState
	hits := CollectHits([]*VNode{button})
	hover.Update(hits, 20, 20)
	_ = CollectCursorHits([]*VNode{button})
	HitTest(hits, 20, 20)()
	hover.Update(hits, -1, -1)
	if enter != 1 || leave != 1 || click != 1 {
		t.Fatalf("callbacks changed: enter=%d leave=%d click=%d", enter, leave, click)
	}
	button.Attrs["disabled"] = true
	if HandCursor(CollectCursorHits([]*VNode{button}), 20, 20) {
		t.Fatal("disabling a button should refresh a stationary cursor")
	}
	if HandCursor(CollectCursorHits(nil), 20, 20) {
		t.Fatal("removing a button should reset the cursor")
	}
}
