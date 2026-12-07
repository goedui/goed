package runtime

import "testing"

func TestCollectedClipChainsSurviveSiblingAndNextFrame(t *testing.T) {
	button := func(x float32) *VNode {
		n := H("button", Props{OnClick: func() {}})
		n.X, n.Y, n.W, n.H = x, 0, 150, 40
		return n
	}
	left := H("div", Props{Style: Style{OverflowX: OverflowHidden}}, button(0))
	left.X, left.Y, left.W, left.H = 0, 0, 50, 40
	right := H("div", Props{Style: Style{OverflowX: OverflowHidden}}, button(100))
	right.X, right.Y, right.W, right.H = 100, 0, 50, 40
	hits := CollectHits([]*VNode{left, right})
	if !hits[0].Contains(20, 20) || hits[0].Contains(80, 20) || !hits[1].Contains(120, 20) || hits[1].Contains(160, 20) {
		t.Fatal("sibling clips must be independent")
	}
	left.W, right.W = 200, 200
	_ = CollectHits([]*VNode{left, right})
	if hits[0].Contains(80, 20) || hits[1].Contains(160, 20) {
		t.Fatal("new collection must not mutate previous clip snapshots")
	}
}
