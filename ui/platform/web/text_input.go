//go:build js && wasm

package web

import (
	"strings"
	"syscall/js"
)

const inputSentinel = "\u200b"

type compositionCommit struct {
	text string
	at   float64
}

func (h *host) resetInputBuffer() {
	h.textarea.Set("value", inputSentinel)
	h.textarea.Call("setSelectionRange", 1, 1)
}

func (h *host) inputActive() bool {
	return js.Global().Get("document").Get("activeElement").Equal(h.textarea)
}

func (h *host) syncInputFocus(allowFocus bool) {
	wants := h.opts.InputFocused == nil || h.opts.InputFocused()
	if h.inputActive() {
		if !wants {
			h.textarea.Call("blur")
		}
	} else if wants && allowFocus {
		h.textarea.Call("focus", map[string]any{"preventScroll": true})
	}
}

func (h *host) onBeforeInput(_ js.Value, args []js.Value) any {
	e := args[0]
	if h.composing || eventFlag(e, "isComposing") || !eventFlag(e, "cancelable") {
		return nil
	}
	if h.inputCommand(e.Get("inputType").String()) {
		e.Call("preventDefault")
		h.imeCommit = compositionCommit{}
		h.resetInputBuffer()
	}
	return nil
}

// The input listener also covers noncancelable beforeinput events.
func (h *host) onTextInput(_ js.Value, args []js.Value) any {
	e := args[0]
	if h.composing || eventFlag(e, "isComposing") {
		return nil
	}
	typ := e.Get("inputType").String()
	text := strings.TrimPrefix(h.textarea.Get("value").String(), inputSentinel)
	if data := e.Get("data"); data.Type() == js.TypeString {
		text = data.String()
	}
	h.resetInputBuffer()
	commit := h.imeCommit
	h.imeCommit = compositionCommit{}
	switch typ {
	case "insertCompositionText", "insertFromComposition":
		return nil // Already delivered by compositionend.
	case "", "insertText":
		// Some IMEs follow compositionend with a second input of the same text.
		if text == commit.text && e.Get("timeStamp").Float()-commit.at <= 50 {
			return nil
		}
	}
	if !h.inputCommand(typ) && text != "" {
		h.commitText(text)
		h.requestFrame()
	}
	return nil
}

func (h *host) inputCommand(typ string) bool {
	var key int
	var ctrl, shift bool
	switch typ {
	case "deleteContent", "deleteContentBackward", "deleteSoftLineBackward":
		key = 0x08
	case "deleteWordBackward":
		key, ctrl = 0x08, true
	case "deleteContentForward", "deleteSoftLineForward":
		key = 0x2E
	case "deleteWordForward":
		key, ctrl = 0x2E, true
	case "insertParagraph", "insertLineBreak":
		key = vkEnter
	case "historyUndo":
		key, ctrl = 'Z', true
	case "historyRedo":
		key, ctrl, shift = 'Z', true, true
	default:
		return false
	}
	h.emitKey(key, 0, true, ctrl, shift, false)
	h.requestFrame()
	return true
}

func eventFlag(e js.Value, name string) bool {
	v := e.Get(name)
	return v.Type() == js.TypeBoolean && v.Bool()
}

func (h *host) onCopyCut(_ js.Value, args []js.Value) any {
	e := args[0]
	if e.Get("target").Equal(h.textarea) {
		e.Call("preventDefault")
	}
	return nil
}
