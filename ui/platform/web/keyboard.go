//go:build js && wasm

package web

import (
	"strings"
	"syscall/js"
)

func (h *host) emitKey(key int, char rune, down, ctrl, shift, alt bool) {
	if h.opts.Key == nil {
		return
	}
	h.opts.Key(key, char, down, ctrl, shift, alt)
}

func (h *host) onKeyDown(this js.Value, args []js.Value) any {
	h.stopMomentum()
	e := args[0]
	if h.foreignEditable(e) {
		return nil
	}
	// 输入法组合中的按键全部交给 IME：keyCode 229 是「正在组合」的
	// 历史约定，Chrome 起手那一下 isComposing 还是 false，只看它不够。
	if h.composing || e.Get("isComposing").Bool() || e.Get("keyCode").Int() == 229 {
		return nil
	}
	h.imeCommit = compositionCommit{}
	ctrl := e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool()
	shift := e.Get("shiftKey").Bool()
	alt := e.Get("altKey").Bool()
	key := e.Get("key").String()

	// Ctrl+V 不转发：编辑框收到 Ctrl+V 会去读 platform.ClipboardGet，而浏览器里
	// 同步读剪贴板做不到（navigator.clipboard 全是 Promise）。交给下面的 paste 事件
	// 当「上屏文本」送进去——那条路既不弹权限框，也不用猜用户什么时候按的 Ctrl。
	if ctrl && !alt && (key == "v" || key == "V") {
		return nil
	}
	char := rune(0)
	if !ctrl && !alt {
		char = charFromKey(key)
	}
	h.emitKey(vkFromEvent(e), char, true, ctrl, shift, alt)
	h.syncInputFocus(true)
	h.requestFrame()
	if !letBrowserHandle(key, ctrl, shift) {
		e.Call("preventDefault")
	}
	return nil
}

func (h *host) onKeyUp(this js.Value, args []js.Value) any {
	e := args[0]
	if h.foreignEditable(e) || h.composing {
		return nil
	}
	h.emitKey(vkFromEvent(e), 0, false,
		e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool(),
		e.Get("shiftKey").Bool(), e.Get("altKey").Bool())
	return nil
}

func (h *host) onCompositionStart(this js.Value, args []js.Value) any {
	h.composing = true
	h.imeCommit = compositionCommit{}
	if h.opts.Composition != nil {
		h.opts.Composition("", 0)
	}
	h.requestFrame()
	return nil
}

func (h *host) onCompositionUpdate(this js.Value, args []js.Value) any {
	text := args[0].Get("data").String()
	if h.opts.Composition != nil {
		// 浏览器不给组合串内的光标位置，只能按「光标在末尾」报。
		h.opts.Composition(text, len([]rune(text)))
	}
	h.requestFrame()
	return nil
}

func (h *host) onCompositionEnd(this js.Value, args []js.Value) any {
	h.composing = false
	if h.opts.Composition != nil {
		h.opts.Composition("", 0)
	}
	e := args[0]
	text := e.Get("data").String()
	h.imeCommit = compositionCommit{text: text, at: e.Get("timeStamp").Float()}
	h.commitText(text)
	h.resetInputBuffer()
	h.requestFrame()
	return nil
}

func (h *host) onPaste(this js.Value, args []js.Value) any {
	e := args[0]
	if h.foreignEditable(e) || h.opts.InputFocused != nil && !h.opts.InputFocused() {
		return nil
	}
	cd := e.Get("clipboardData")
	if !cd.Truthy() {
		// Some mobile browsers only expose pasted text through input.
		return nil
	}
	e.Call("preventDefault")
	text := cd.Call("getData", "text/plain").String()
	if text == "" {
		text = cd.Call("getData", "text").String()
	}
	if text == "" {
		return nil
	}
	// paste 是浏览器里唯一「不需要权限、同步拿到内容」的剪贴板读法，
	// 顺手把内容记进缓存，给还会走 platform.ClipboardGet 的调用方用。
	clipCache = text
	h.commitText(text)
	h.requestFrame()
	return nil
}

func (h *host) commitText(text string) {
	if text == "" {
		return
	}
	// Bulk input is separate from key presses: a pasted newline must not submit a form.
	if h.opts.TextInput != nil && h.opts.TextInput(text) {
		return
	}
	if h.opts.Key == nil {
		return
	}
	for _, r := range text {
		if r == '\r' {
			continue
		}
		if r == '\n' {
			// 换行按回车送：编辑框里 '\n' 走的是「插入字符」那条路，
			// 而 char < 32 会被当成控制字符丢掉，退化成什么都不发生。
			h.opts.Key(vkEnter, 0, true, false, false, false)
			continue
		}
		h.opts.Key(0, r, true, false, false, false)
	}
}

func vkFromEvent(e js.Value) int {
	if key := vkFromCode(e.Get("code").String()); key != 0 {
		return key
	}
	return vkFromCode(e.Get("key").String())
}

// charFromKey 从 KeyboardEvent.key 取文本字符。返回 0 表示「不是文本输入」。
func charFromKey(key string) rune {
	r := []rune(key)
	if len(r) != 1 || r[0] < 32 {
		return 0
	}
	return r[0]
}

// letBrowserHandle 决定哪些按键不拦。
//
// 拦得太狠会让刷新 / 开发者工具都按不出来（canvas 应用很容易掉进这个坑），放得太松
// 又会让 Tab 把焦点移走、空格滚动页面。
func letBrowserHandle(key string, ctrl, shift bool) bool {
	switch key {
	case "F5", "F11", "F12":
		return true
	}
	if ctrl {
		switch key {
		case "r", "R": // 刷新
			return true
		case "I", "J": // 开发者工具（Ctrl+Shift+I / J）
			return shift
		}
	}
	return false
}

// ===== 虚拟键 ==========================================================

const (
	vkEnter = 0x0D
)

var codeKeys = map[string]int{
	"Backspace": 0x08, "Tab": 0x09, "Enter": 0x0D, "NumpadEnter": 0x0D,
	"ShiftLeft": 0x10, "ShiftRight": 0x10,
	"ControlLeft": 0x11, "ControlRight": 0x11,
	"AltLeft": 0x12, "AltRight": 0x12,
	"CapsLock": 0x14, "Escape": 0x1B, "Space": 0x20,
	"PageUp": 0x21, "PageDown": 0x22, "End": 0x23, "Home": 0x24,
	"ArrowLeft": 0x25, "ArrowUp": 0x26, "ArrowRight": 0x27, "ArrowDown": 0x28,
	"Insert": 0x2D, "Delete": 0x2E,
	"Minus": 0xBD, "Equal": 0xBB, "BracketLeft": 0xDB, "BracketRight": 0xDD,
	"Backslash": 0xDC, "Semicolon": 0xBA, "Quote": 0xDE, "Backquote": 0xC0,
	"Comma": 0xBC, "Period": 0xBE, "Slash": 0xBF,
}

// vkFromCode 把 KeyboardEvent.code（物理键位）换成 Windows VK 号。
//
// 用 code 而不是 key：ui/runtime 的 KeyA..KeyZ 与 VK_* 对齐，快捷键要的是「按了
// 哪个键」而非「打出了什么字」——Ctrl+Shift+1 在美式键盘上 key 是 "!"，用 key
// 推出的 VK 就不是 VK_1；用 code 也天然免疫输入法 / 大小写状态。
func vkFromCode(code string) int {
	if v, ok := codeKeys[code]; ok {
		return v
	}
	switch {
	case len(code) == 4 && strings.HasPrefix(code, "Key"):
		// KeyA..KeyZ → 0x41..0x5A（正好是 'A'..'Z' 的 ASCII）
		return int(code[3])
	case len(code) == 6 && strings.HasPrefix(code, "Digit"):
		return int(code[5])
	case len(code) == 7 && strings.HasPrefix(code, "Numpad"):
		if c := code[6]; c >= '0' && c <= '9' {
			return 0x60 + int(c-'0')
		}
	case strings.HasPrefix(code, "F"):
		n := 0
		for i := 1; i < len(code); i++ {
			if code[i] < '0' || code[i] > '9' {
				return 0
			}
			n = n*10 + int(code[i]-'0')
		}
		if n >= 1 && n <= 24 {
			return 0x70 + n - 1
		}
	}
	return 0
}
