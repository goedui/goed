package components

import (
	"strings"
	"unicode/utf8"
)

// ===== 行列 ↔ 字节偏移 ==================================================
//
// 下面几个方法供「状态栏显示行列」「按行列定位光标」使用。布局尚未建立时
// 统一退化为按硬换行切分，因此打开文件后立刻定位不必等第一帧绘制。

// moveToLineCol 把光标移到 0 基的 (行, 列)，列按 rune 计。
func (st *editState) moveToLineCol(line, col int) {
	if line < 0 {
		line = 0
	}
	if col < 0 {
		col = 0
	}
	// 行列是在显示文本上数的；密码框里一行 N 个圆点仍对应 N 个 rune。
	text := st.displayText()
	off := 0
	if st.layout != nil && st.layout.sparse() {
		if line > st.layout.maxLine {
			line = st.layout.maxLine
		}
		off = st.layout.lineStart(line)
		end := st.layout.lineEnd(line)
		for i := 0; i < col; i++ {
			next := nextRuneIn(text, off)
			if next == off || next > end {
				break
			}
			off = next
		}
	} else if st.layout != nil && len(st.layout.points) > 0 {
		if line > st.layout.maxLine {
			line = st.layout.maxLine
		}
		for _, p := range st.layout.points {
			if p.line == line {
				off = p.off
				break
			}
		}
		for i := 0; i < col; i++ {
			next := nextRuneIn(text, off)
			if next == off || st.layout.pointAt(next).line != line {
				break
			}
			off = next
		}
	} else {
		lines := strings.Split(text, "\n")
		if line >= len(lines) {
			line = len(lines) - 1
		}
		for i := 0; i < line; i++ {
			off += len(lines[i]) + 1
		}
		runes := []rune(lines[line])
		if col > len(runes) {
			col = len(runes)
		}
		off += len(string(runes[:col]))
	}
	st.caret = clampCaret(st.value, st.valueOffsetFromDisplay(off))
	st.anchor = st.caret
	st.scrollSync = true
}

func nextRuneIn(s string, off int) int {
	if off < 0 || off >= len(s) {
		return off
	}
	_, size := utf8.DecodeRuneInString(s[off:])
	return off + size
}

// caretLineCol 返回光标的 0 基 (行, 列)；列按 rune 计，软换行也算一行。
func (st *editState) caretLineCol() (line, col int) {
	text := st.displayText()
	at := clampCaret(text, st.displayOffset(st.caretOffset()))
	if st.layout != nil && st.layout.sparse() {
		line = st.layout.lineForOffset(at)
		start := clampCaret(text, st.layout.lineStart(line))
		if at > start {
			col = utf8.RuneCountInString(text[start:at])
		}
		return line, col
	}
	if st.layout != nil && len(st.layout.points) > 0 {
		p := st.layout.pointAt(at)
		line = p.line
		start := 0
		for _, q := range st.layout.points {
			if q.line == line {
				start = q.off
				break
			}
		}
		start = clampCaret(text, start)
		if at > start {
			col = utf8.RuneCountInString(text[start:at])
		}
		return line, col
	}
	line = strings.Count(text[:at], "\n")
	start := strings.LastIndexByte(text[:at], '\n') + 1
	col = utf8.RuneCountInString(text[start:at])
	return line, col
}
