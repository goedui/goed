package components

import (
	"strings"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestCodeLinkPaintTracksModifiersPointerAndWrapping(t *testing.T) {
	for _, large := range []bool{false, true} {
		for _, wrap := range []bool{false, true} {
			const id = "code-link-paint"
			ResetInputState(id)
			text := "package main\nimport \"example.test/path/to/library\"\n"
			if large {
				text += strings.Repeat("// padding\n", 1000)
			}
			start := strings.Index(text, "example")
			end := strings.Index(text, "library") + len("library")
			accent := runtime.RGB(20, 130, 240)
			options := CodeEditorOptions{Language: "go", WordWrap: wrap, DefinitionColor: accent, DefinitionRange: func(at int) (int, int) {
				if at >= start && at < end {
					return start, end
				}
				return 0, 0
			}}
			inst := runtime.MountWith(codeEditorView, func() {}, runtime.Props{State: codeEditorProps{runtime.Props{ID: id, Value: text, State: options, Style: runtime.Style{Flex: 1, FontSize: 14}}, "go"}})
			nodes := inst.Render()
			ctx := &mockContext{w: 240, h: 200}
			renderer.PaintTree(ctx, nodes, theme.Dark)
			n := runtime.FindByID(nodes, id)
			st := stateFor(n)
			point := st.layout.pointAt(start)
			x := n.X + inputPad + point.x + 1
			y := n.Y + inputTopPad + float32(point.line)*st.layout.lineH + st.layout.lineH/2
			renderer.SetPointer(x, y, false)
			SelectRange(n, 0, 7)
			paint := func() int {
				ctx.fills = nil
				renderer.PaintTree(ctx, nodes, theme.Dark)
				count := 0
				for _, fill := range ctx.fills {
					if fill.c == renderer.ColorFrom(accent) && fill.h == 1.5 && fill.w > 1 {
						count++
					}
				}
				return count
			}
			runtime.DispatchKeyUp(nodes, runtime.KeyEvent{Key: runtime.KeyControl})
			if paint() != 0 {
				t.Fatal("link visible without Ctrl")
			}
			runtime.DispatchKey(nodes, runtime.KeyEvent{Key: runtime.KeyControl, Down: true, Ctrl: true})
			if count := paint(); count == 0 || wrap && count < 2 {
				t.Fatalf("large=%v wrap=%v underline segments=%d", large, wrap, count)
			}
			if from, to, has := SelectedRange(n); !has || from != 0 || to != 7 {
				t.Fatal("link paint moved selection")
			}
			renderer.SetPointer(n.X+inputPad+1, n.Y+inputTopPad+st.layout.lineH/2, false)
			if paint() != 0 {
				t.Fatal("link remained after pointer left import")
			}
			renderer.SetPointer(x, y, false)
			runtime.DispatchKeyUp(nodes, runtime.KeyEvent{Key: runtime.KeyControl})
			if paint() != 0 {
				t.Fatal("link remained after releasing Ctrl")
			}
			ResetInputState(id)
		}
	}
}
