package components

import (
	"strings"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestCodePointerUsesGlyphLayoutWithoutMovingSelection(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		id := "code-pointer-test"
		ResetInputState(id)
		text := "package main\n" + strings.Repeat("word ", 25) + "\n中文 hello()\n"
		selected, hovered := -1, -1
		options := CodeEditorOptions{WordWrap: wrap, OnDefinition: func(at int) { selected = at }, OnHover: func(at int, x, y float32) { hovered = at }}
		props := runtime.Props{ID: id, Value: text, State: options, Style: runtime.Style{Flex: 1, FontSize: 14}}
		inst := runtime.MountWith(codeEditorView, func() {}, runtime.Props{State: codeEditorProps{props, "go"}})
		nodes := inst.Render()
		ctx := &mockContext{w: 300, h: 450}
		renderer.PaintTree(ctx, nodes, theme.Dark)
		n := runtime.FindByID(nodes, id)
		st := stateFor(n)
		SelectRange(n, 0, 7)
		at := strings.Index(text, "hello")
		point := st.layout.pointAt(at)
		x, y := n.X+inputPad+point.x+1-st.scrollX, n.Y+inputTopPad+float32(point.line)*st.layout.lineH+st.layout.lineH/2-st.scrollY
		// Horizontal/vertical offsets must be applied before mapping to source bytes.
		st.scrollX, st.scrollY = 8, st.layout.lineH
		x, y = x-8, y-st.layout.lineH
		got, ok := TextOffsetAt(n, x, y)
		if !ok || got != at {
			t.Fatalf("wrap=%v glyph offset=%d want=%d hit=%v", wrap, got, at, ok)
		}
		unicodeAt := strings.Index(text, "中文")
		unicodePoint, nextPoint := st.layout.pointAt(unicodeAt), st.layout.pointAt(unicodeAt+len("中"))
		ux := n.X + inputPad + unicodePoint.x + (nextPoint.x-unicodePoint.x)*.8 - st.scrollX
		uy := n.Y + inputTopPad + float32(unicodePoint.line)*st.layout.lineH + st.layout.lineH/2 - st.scrollY
		// Restore horizontal scroll for the first glyph to remain inside the viewport.
		st.scrollX = 0
		ux += 8
		if offset, hit := TextOffsetAt(n, ux, uy); !hit || offset != unicodeAt {
			t.Fatalf("Unicode glyph mapped to %d hit=%v want=%d", offset, hit, unicodeAt)
		}
		st.scrollX = 8
		if from, to, has := SelectedRange(n); !has || from != 0 || to != 7 {
			t.Fatal("hover moved selection")
		}
		renderer.SetPointer(x, y, false)
		n.Attrs["onPointerMove"].(func(float32, float32))(x, y)
		if hovered != at {
			t.Fatal("hover did not receive source offset")
		}
		n.OnClick()
		if selected != -1 {
			t.Fatal("plain click navigated")
		}
		runtime.DispatchKey(nodes, runtime.KeyEvent{Down: true, Key: runtime.KeyControl, Ctrl: true})
		n.OnClick()
		if selected != at {
			t.Fatal("Ctrl+click did not navigate")
		}
		runtime.DispatchKeyUp(nodes, runtime.KeyEvent{Key: runtime.KeyControl})
		n.OnLeave()
		if hovered != -1 {
			t.Fatal("leave did not cancel hover")
		}
		ResetInputState(id)
	}
}
