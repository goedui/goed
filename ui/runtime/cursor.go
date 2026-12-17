package runtime

type CursorShape uint8

type CursorQuery func(x, y float32) CursorShape

func (q CursorQuery) Resolve(x, y float32, hand func(float32, float32) bool) CursorShape {
	if q != nil {
		return q(x, y)
	}
	if hand != nil && hand(x, y) {
		return CursorHand
	}
	return CursorArrow
}

const (
	CursorArrow CursorShape = iota
	CursorHand
	CursorText
)

func textTarget(n *VNode) bool {
	if n.Tag == "input" || n.Tag == "textarea" {
		return true
	}
	if n.Attrs == nil {
		return false
	}
	if n.Attrs["onTextInput"] != nil {
		return true
	}
	sel, _ := n.Attrs["selectable"].(bool)
	return sel
}

// CollectCursorHits caches cursor regions after layout without changing event targets.
func CollectCursorHits(nodes []*VNode) []Hit {
	return collectHits(nodes, cursorTarget)
}

func cursorTarget(n *VNode) bool {
	if n == nil || n.W <= 0 || n.H <= 0 {
		return false
	}
	// Disabled controls and overlay panels still cover buttons underneath them.
	return n.Tag == "button" || textTarget(n) || OverlayTag(n.Tag) || n.OnClick != nil ||
		n.OnEnter != nil || n.OnLeave != nil || n.Attrs["onPointerDown"] != nil || n.Attrs["onMiddlePointer"] != nil ||
		n.Attrs["onContextMenu"] != nil
}

// HandCursor reports whether the topmost cursor region is an enabled button.
func HandCursor(hits []Hit, x, y float32) bool {
	return CursorAt(hits, x, y) == CursorHand
}

func CursorAt(hits []Hit, x, y float32) CursorShape {
	if x < 0 || y < 0 {
		return CursorArrow
	}
	for i := len(hits) - 1; i >= 0; i-- {
		if h := &hits[i]; h.Contains(x, y) {
			if n := h.node; n != nil && attrEnabled(n) {
				if textTarget(n) {
					return CursorText
				}
				if n.Tag == "button" {
					return CursorHand
				}
			}
			break
		}
	}
	return CursorArrow
}
