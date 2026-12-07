package runtime

func isFocusTab(e KeyEvent) bool {
	return e.Down && e.Key == KeyTab && e.Char == 0 && !e.Ctrl && !e.Alt
}

// Tab stays inside the last visible dialog/menu instead of reaching its backdrop.
func tabFocusScope(nodes []*VNode) ([]*VNode, bool) {
	var overlay *VNode
	Walk(nodes, func(n *VNode) bool {
		if n.W > 0 && n.H > 0 {
			switch n.Tag {
			case "dialog", "ctxmenu", "itemmenu", "popover":
				overlay = n
			}
		}
		return false
	})
	if overlay != nil {
		return []*VNode{overlay}, true
	}
	return nodes, false
}

// Inputs and radio groups follow document order; multiline editors may consume Tab first.
func moveInputFocus(nodes []*VNode, reverse bool) bool {
	var ids []string
	Walk(nodes, func(n *VNode) bool {
		if (n.Tag == "input" || n.Tag == "textarea" || n.Tag == "radio-group") && n.ID() != "" &&
			n.W > 0 && n.H > 0 && attrEnabled(n) {
			ids = append(ids, n.ID())
		}
		return false
	})
	if len(ids) == 0 {
		return false
	}
	next := 0
	if reverse {
		next = len(ids) - 1
	}
	for i, id := range ids {
		if id == FocusedID() {
			step := 1
			if reverse {
				step = -1
			}
			next = (i + step + len(ids)) % len(ids)
			break
		}
	}
	SetFocus(ids[next])
	return true
}
