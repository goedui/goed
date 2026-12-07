//go:build windows

package windows

import (
	"reflect"
	"testing"
)

func TestDecodeWindowUTF16(t *testing.T) {
	var high uint16
	var got []rune
	for _, unit := range []uint16{'中', 0xd83d, 0xde00, 0xd800, 'x', 0xdc00} {
		got = append(got, decodeChar(&high, unit)...)
	}
	if want := []rune("中😀�x�"); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWindowUTF16MessageDispatch(t *testing.T) {
	type message struct {
		kind  uint32
		value uintptr
	}
	for _, tt := range []struct {
		name     string
		messages []message
		text     string
		enters   int
	}{
		{"Unicode text", []message{{wmChar, '中'}, {wmChar, 0xd83d}, {wmChar, 0xde00}}, "中😀", 0},
		{"Alt Unicode text", []message{{wmSysChar, 0xd83d}, {wmSysChar, 0xde00}}, "😀", 0},
		{"Enter after emoji", []message{{wmChar, 0xd83d}, {wmChar, 0xde00}, {wmChar, '\r'}}, "😀", 1},
		{"Alt Enter deduplicated", []message{{wmSysKeyDown, vkReturn}, {wmSysChar, '\r'}}, "", 1},
		{"incomplete pair before Enter", []message{{wmChar, 0xd83d}, {wmChar, '\r'}}, "�", 1},
		{"focus change discards pair", []message{{wmChar, 0xd83d}, {kind: wmKillFocus}, {wmChar, 0xde00}}, "�", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var chars []rune
			var enters int
			h := &host{opts: Options{Key: func(key int, char rune, down, _, _, _ bool) {
				if char != 0 {
					chars = append(chars, char)
				}
				if down && key == vkReturn {
					enters++
				}
			}}}
			for _, m := range tt.messages {
				h.handle(0, m.kind, m.value, 0)
			}
			if string(chars) != tt.text || enters != tt.enters {
				t.Fatalf("text=%q enters=%d, want %q / %d", string(chars), enters, tt.text, tt.enters)
			}
		})
	}
}
