//go:build windows

package windows

import "unicode/utf16"

func decodeChar(high *uint16, unit uint16) []rune {
	var out []rune
	if *high != 0 {
		if unit >= 0xdc00 && unit <= 0xdfff {
			out = append(out, utf16.DecodeRune(rune(*high), rune(unit)))
			*high = 0
			return out
		}
		out = append(out, '\ufffd')
		*high = 0
	}
	if unit >= 0xd800 && unit <= 0xdbff {
		*high = unit
		return out
	}
	if unit >= 0xdc00 && unit <= 0xdfff {
		return append(out, '\ufffd')
	}
	return append(out, rune(unit))
}

func (h *host) emitUTF16(unit uint16) {
	for _, r := range decodeChar(&h.charHigh, unit) {
		h.handleChar(r)
	}
}
