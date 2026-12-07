//go:build windows

package windows

const (
	vkReturn     = 0x0d
	vkProcessKey = 0xe5
)

type keyboardState struct {
	composing         bool
	suppressEnterChar bool
}

func (h *host) handleKeyDown(key int, lParam uintptr) {
	if key == vkProcessKey {
		// Legacy IMEs replace the virtual key, retaining the Return scan code.
		// Remember candidate confirmation even if ENDCOMPOSITION precedes WM_CHAR.
		h.keyboard.suppressEnterChar = h.keyboard.composing && (lParam>>16)&0xff == 0x1c
		return
	}
	h.keyboard.suppressEnterChar = key == vkReturn
	if key == vkReturn && h.keyboard.composing {
		return
	}
	h.emitKey(key, 0, true)
}

func (h *host) handleChar(char rune) {
	if char == '\r' || char == '\n' {
		suppress := h.keyboard.suppressEnterChar || h.keyboard.composing
		h.keyboard.suppressEnterChar = false
		if !suppress {
			// IMEs and virtual keyboards may send WM_CHAR without VK_RETURN.
			h.emitKey(vkReturn, 0, true)
		}
		return
	}
	h.emitKey(0, char, true)
}
