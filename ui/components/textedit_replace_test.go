package components

import (
	"strings"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestReplaceRangeIsAtomicAndPreservesHistory(t *testing.T) {
	const id = "replace-atomic"
	n, got := newArea(t, id, "中文🙂 abc abc", nil)
	t.Cleanup(func() { ResetInputState(id); runtime.SetFocus("") })
	st := stateFor(n)
	st.insert("!")
	if !ReplaceRange(n, len("中文🙂 "), len("中文🙂 abc abc"), "X Y") {
		t.Fatal("replace should succeed")
	}
	if *got != "中文🙂 X Y!" {
		t.Fatalf("replaced value = %q", *got)
	}
	// A fresh controlled node must retain the same edit state.
	n = Textarea(runtime.Props{ID: id, Value: *got, OnInput: func(value string) { *got = value }})
	if !EditOp(n, "undo") || *got != "中文🙂 abc abc!" {
		t.Fatalf("one undo should restore the complete replacement: %q", *got)
	}
	if !EditOp(n, "undo") || *got != "中文🙂 abc abc" {
		t.Fatal("the previous edit should remain undoable")
	}
	if !EditOp(n, "redo") || !EditOp(n, "redo") || *got != "中文🙂 X Y!" {
		t.Fatal("redo should restore both edits")
	}
}

func TestReplaceRangeValidationAndNoop(t *testing.T) {
	n, got := newArea(t, "replace-validation", "🙂abc", nil)
	t.Cleanup(func() { ResetInputState(n.ID()) })
	for _, bounds := range [][2]int{{-1, 0}, {1, 2}, {0, 99}, {5, 4}} {
		if ReplaceRange(n, bounds[0], bounds[1], "x") || *got != "🙂abc" {
			t.Fatal("invalid byte range changed the document")
		}
	}
	if ReplaceRange(n, 0, 4, "🙂") || len(stateFor(n).undo) != 0 {
		t.Fatal("identical replacement should not add undo history")
	}
	n.Attrs["readonly"] = true
	if ReplaceRange(n, 0, 4, "x") {
		t.Fatal("readonly input was changed")
	}
	delete(n.Attrs, "readonly")
	if !ReplaceRange(n, 4, 4, "x") || !ReplaceRange(n, 5, 5, "y") {
		t.Fatal("zero-width replacements should insert text")
	}
	if !EditOp(n, "undo") || *got != "🙂xabc" {
		t.Fatal("two atomic one-character inserts must not coalesce")
	}
}

func TestTextHighlightsPaintVisibleMatchesWithoutSelection(t *testing.T) {
	for _, large := range []bool{false, true} {
		for _, nowrap := range []bool{false, true} {
			text := "🙂alpha\nbeta\n"
			if large {
				text = strings.Repeat(text, 1000)
			}
			const id = "find-highlights-paint"
			ResetInputState(id)
			bg := runtime.RGB(240, 210, 100)
			n := Textarea(runtime.Props{
				ID: id, Value: text, Nowrap: nowrap,
				TextHighlights: []runtime.TextHighlight{{From: 4, To: 12, Background: bg}, {From: 13, To: 13, Background: bg}},
				Style:          runtime.Style{Width: 160, Height: 80},
			})
			n.W, n.H = 160, 80
			ctx := &mockContext{w: 160, h: 80}
			paintTextarea(ctx, n, renderer.TextStyle{FontSize: 14}, theme.Light)
			count := 0
			for _, fill := range ctx.fills {
				if fill.c == renderer.ColorFrom(bg) {
					count++
					if fill.w <= 0 || fill.h <= 0 {
						t.Fatal("match highlight has no area")
					}
				}
			}
			if count < 3 {
				t.Fatalf("large=%v nowrap=%v: multiline and zero-width highlights = %d, want >= 3", large, nowrap, count)
			}
			if _, _, selected := SelectedRange(n); selected {
				t.Fatal("highlight painting changed the actual selection")
			}
			ResetInputState(id)
		}
	}
}

func TestInputHonorsCustomKeyHandler(t *testing.T) {
	const id = "find-input-custom-key"
	runtime.SetFocus(id)
	t.Cleanup(func() { ResetInputState(id); runtime.SetFocus("") })
	n := Input(runtime.Props{ID: id, Value: "abc", OnKeyDown: func(e runtime.KeyEvent) bool {
		return e.Key == runtime.KeyBackspace
	}})
	if !runtime.DispatchKey([]*runtime.VNode{n}, runtime.KeyEvent{Key: runtime.KeyBackspace, Down: true}) || stateFor(n).value != "abc" {
		t.Fatal("custom key handler should precede the editing core")
	}
}

func TestTextHighlightAtWrapBoundaryPaintsOnce(t *testing.T) {
	const id = "find-wrap-boundary"
	ResetInputState(id)
	t.Cleanup(func() { ResetInputState(id) })
	bg := runtime.RGB(240, 210, 100)
	n := Textarea(runtime.Props{ID: id, Value: "abcdefghijklmnop", Style: runtime.Style{Width: 80, Height: 200}})
	n.W, n.H = 80, 200
	ctx := &mockContext{w: 80, h: 200}
	style := renderer.TextStyle{FontSize: 14}
	paintTextarea(ctx, n, style, theme.Light)
	lay := stateFor(n).layout
	if lay.maxLine == 0 {
		t.Fatal("sample should wrap")
	}
	start := lay.lineByteStart(1)
	for _, end := range []int{start, start + 1} {
		n.Props.TextHighlights = []runtime.TextHighlight{{From: start, To: end, Background: bg}}
		ctx.fills = nil
		paintTextarea(ctx, n, style, theme.Light)
		count := 0
		for _, fill := range ctx.fills {
			if fill.c == renderer.ColorFrom(bg) {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("range [%d,%d) painted %d times at a soft wrap", start, end, count)
		}
	}
}
