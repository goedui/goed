package components

import (
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestCanvasReportsFocusedCaretForIME(t *testing.T) {
	previous := runtime.FocusedID()
	t.Cleanup(func() { runtime.SetFocus(previous) })
	n := Canvas(runtime.Props{ID: "ime-terminal", Style: runtime.Style{Width: 300, Height: 120}})
	n.Attrs["onCaretRect"] = func() (float32, float32, float32, float32, bool) { return 40, 60, 8, 18, true }
	renderer.PaintTree(&mockContext{w: 320, h: 160}, []*runtime.VNode{n}, theme.Dark)
	runtime.SetFocus("ime-terminal")
	x, y, w, h, ok := FocusedCaretRect()
	if !ok || x != 40 || y != 60 || w != 8 || h != 18 {
		t.Fatalf("IME caret = %v,%v,%v,%v,%v", x, y, w, h, ok)
	}
	runtime.SetFocus("unmounted-canvas")
	if _, _, _, _, ok := FocusedCaretRect(); ok {
		t.Fatal("unfocused canvas supplied a caret")
	}
}
