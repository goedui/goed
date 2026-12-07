package components

import (
	"unicode/utf8"

	"github.com/goedui/goed/ui/platform"
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

// ReplaceRange applies one atomic edit and reports the new value through onInput.
func ReplaceRange(n *runtime.VNode, from, to int, text string) bool {
	if n == nil || (n.Tag != "input" && n.Tag != "textarea") ||
		renderer.AttrBool(n, "readonly") || !renderer.Enabled(n) {
		return false
	}
	st := stateFor(n)
	if from < 0 || to < from || to > len(st.value) ||
		clampCaret(st.value, from) != from || clampCaret(st.value, to) != to || !utf8.ValidString(text) {
		return false
	}
	removed := st.value[from:to]
	if removed == text {
		return false
	}
	caret, anchor := st.caret, st.anchor
	st.value = st.value[:from] + text + st.value[to:]
	st.restoreCaret(from+len(text), from+len(text))
	st.record(editSnap{
		off: from, removed: removed, inserted: text, atomic: true,
		caret: caret, anchor: anchor, caretAfter: st.caret, anchorAfter: st.anchor,
	})
	resetBlink()
	if fn := onString(n, "onInput"); fn != nil {
		fn(st.value)
	}
	platform.RequestFrame()
	return true
}
