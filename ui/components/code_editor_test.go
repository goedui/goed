package components

import (
	"strings"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestCodeEditorPreservesNativeEditingAndGutter(t *testing.T) {
	const id = "native-code-test"
	defer ResetInputState(id)
	text := "package main\n\nfunc main() {\n    println(\"你好\")\n}\n"
	var changed string
	inst := runtime.MountWith(codeEditorView, func() {}, runtime.Props{State: codeEditorProps{runtime.Props{ID: id, Value: text, OnInput: func(s string) { changed = s }, Style: runtime.Style{Flex: 1, FontSize: 16}}, "go"}})
	nodes := inst.Render()
	ctx := &mockContext{w: 700, h: 400}
	renderer.PaintTree(ctx, nodes, theme.Dark)
	n := runtime.FindByID(nodes, id)
	if n == nil || n.Tag != "textarea" {
		t.Fatal("native textarea was not mounted")
	}
	if !strings.Contains(strings.Join(ctx.texts, ""), "1") {
		t.Fatal("line number missing")
	}
	runtime.SetFocus(id)
	MoveCaret(n, 3, 4)
	if !ReplaceRange(n, 0, 7, "module") {
		t.Fatal("range edit failed")
	}
	if !strings.HasPrefix(changed, "module main") {
		t.Fatalf("text not propagated: %q", changed)
	}
	if !EditOp(n, "undo") || changed != text {
		t.Fatal("native undo did not restore document")
	}
}

func TestCodeEditorSoftWrapPreservesLogicalPositions(t *testing.T) {
	const id = "wrapped-code-test"
	defer ResetInputState(id)
	text := strings.Repeat("abc ", 25) + "\n中文 second line\nlast"
	options := CodeEditorOptions{Language: "go", WordWrap: true}
	props := runtime.Props{ID: id, Value: text, State: options, Style: runtime.Style{Flex: 1, FontSize: 14}}
	inst := runtime.MountWith(codeEditorView, func() {}, runtime.Props{State: codeEditorProps{props, "go"}})
	nodes := inst.Render()
	ctx := &mockContext{w: 220, h: 350}
	renderer.PaintTree(ctx, nodes, theme.Dark)
	n := runtime.FindByID(nodes, id)
	st := stateFor(n)
	if st.layout.maxLine <= 2 {
		t.Fatal("long line did not wrap")
	}
	MoveCaret(n, 1, 2)
	if line, col := CaretLineCol(n); line != 1 || col != 2 {
		t.Fatalf("source position = %d:%d", line, col)
	}
	if offset := st.caretOffset(); offset != len(strings.Repeat("abc ", 25))+1+len("中文") {
		t.Fatalf("logical caret byte = %d", offset)
	}
	if got := runtime.FindByID(nodes, id+"-gutter"); got == nil || got.W != 56 {
		t.Fatal("gutter missing")
	}
}

func TestCodeEditorHidesOnlyNumbersAndKeepsBreakpointGutter(t *testing.T) {
	const id = "hidden-number-test"
	defer ResetInputState(id)
	options := CodeEditorOptions{Language: "go", HideLineNumbers: true}
	props := runtime.Props{ID: id, Value: "package main\n", State: options, Style: runtime.Style{Flex: 1}}
	inst := runtime.MountWith(codeEditorView, func() {}, runtime.Props{State: codeEditorProps{props, "go"}})
	nodes := inst.Render()
	ctx := &mockContext{w: 400, h: 200}
	renderer.PaintTree(ctx, nodes, theme.Dark)
	if g := runtime.FindByID(nodes, id+"-gutter"); g == nil || g.W != 18 {
		t.Fatal("breakpoint gutter width")
	}
	for _, text := range ctx.texts {
		if text == "1" || text == "2" {
			t.Fatal("hidden line numbers were painted")
		}
	}
}
