package runtime

// HoverState remembers the last target across layout changes and pointer events.
type HoverState struct {
	hit   *Hit
	index int
}

func (s *HoverState) Update(hits []Hit, x, y float32) bool {
	nextIndex := hoverIndex(hits, x, y)
	var next *Hit
	if nextIndex >= 0 {
		next = &hits[nextIndex]
	}
	prev, prevIndex := s.hit, s.index
	s.hit, s.index = next, nextIndex
	changed := !sameHoverTarget(prev, prevIndex, next, nextIndex)
	if changed {
		if prev != nil && prev.OnLeave != nil {
			prev.OnLeave()
		}
		if next != nil && next.OnEnter != nil {
			next.OnEnter()
		}
	}
	if next != nil && next.node != nil {
		if move, ok := next.node.Attrs["onPointerMove"].(func(float32, float32)); ok {
			move(x, y)
		}
	}
	return changed
}

func sameHoverTarget(a *Hit, ai int, b *Hit, bi int) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.node == nil || b.node == nil {
		return false
	}
	if a.node == b.node {
		return true
	}
	if a.node.Tag != b.node.Tag {
		return false
	}
	if id, other := a.node.ID(), b.node.ID(); id != "" || other != "" {
		return id == other
	}
	// Nodes without an ID have positional identity.
	return ai == bi && a.node.Props.Key == b.node.Props.Key
}
