package components

import (
	"strings"
	"unicode/utf8"
)

// Source positions remain logical lines even when the view is soft-wrapped.
func codeCaretLineCol(st *editState) (int, int) {
	text := st.value
	at := clampCaret(text, st.caretOffset())
	line := strings.Count(text[:at], "\n")
	start := strings.LastIndexByte(text[:at], '\n') + 1
	return line, utf8.RuneCountInString(text[start:at])
}
func codeMoveCaret(st *editState, line, col int) {
	text := st.value
	off := 0
	for i := 0; i < max(0, line); i++ {
		next := strings.IndexByte(text[off:], '\n')
		if next < 0 {
			off = len(text)
			break
		}
		off += next + 1
	}
	for i := 0; i < max(0, col) && off < len(text) && text[off] != '\n'; i++ {
		_, n := utf8.DecodeRuneInString(text[off:])
		off += n
	}
	st.caret = off
	st.anchor = off
	st.scrollSync = true
}
