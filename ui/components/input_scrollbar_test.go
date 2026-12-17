package components

import (
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/theme"
)

func TestCompactInputDoesNotPaintOrDragVerticalScrollbar(t *testing.T) {
	n, _ := newInput("compact-no-vertical-bar", "Search", nil)
	n.X, n.Y, n.W, n.H = 10, 20, 200, 24
	ctx := &mockContext{w: 400, h: 200}
	style := renderer.TextStyle{FontSize: 24}
	paintInput(ctx, n, style, theme.Dark)
	for _, fill := range ctx.rounds {
		if fill.x == n.X+n.W-6 && fill.w == 3.5 {
			t.Fatal("a single-line input displayed a vertical scrollbar")
		}
	}
	renderer.SetPointer(n.X+n.W-4, n.Y+8, false)
	if beginBarDrag(n) {
		t.Fatal("single-line text selection was intercepted by a vertical scrollbar")
	}
	n.Attrs["multiline"] = true
	ctx.rounds = nil
	paintInput(ctx, n, style, theme.Dark)
	found := false
	for _, fill := range ctx.rounds {
		found = found || fill.x == n.X+n.W-6 && fill.w == 3.5
	}
	if !found || !beginBarDrag(n) {
		t.Fatal("multiline inputs lost their vertical scrollbar")
	}
	stateFor(n).barDrag = 0
}
