package runtime

import (
	"strings"
	"testing"
)

func TestPointerMoveWithinTargetAndTransitionOrdering(t *testing.T) {
	var log []string
	makeNode := func(id string, x float32) *VNode {
		n := H("box", Props{ID: id, OnMouseEnter: func() { log = append(log, "enter "+id) }, OnMouseLeave: func() { log = append(log, "leave "+id) }, OnPointerMove: func(float32, float32) { log = append(log, "move "+id) }})
		n.X, n.Y, n.W, n.H = x, 0, 40, 40
		return n
	}
	hits := CollectHits([]*VNode{makeNode("a", 0), makeNode("b", 50)})
	var hover HoverState
	hover.Update(hits, 10, 10)
	if hover.Update(hits, 11, 10) {
		t.Fatal("same-target motion changed hover identity")
	}
	hover.Update(hits, 60, 10)
	if got := strings.Join(log, ","); got != "enter a,move a,move a,leave a,enter b,move b" {
		t.Fatalf("callback order: %s", got)
	}
}
