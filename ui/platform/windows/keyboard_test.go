//go:build windows

package windows

import (
	"testing"

	"github.com/goedui/goed/ui/runtime"
)

func TestEnterMessageSequences(t *testing.T) {
	type message struct {
		kind   uint32
		value  uintptr
		lParam uintptr
	}
	const enterScan = 0x1c << 16
	down := message{wmKeyDown, runtime.KeyEnter, enterScan}
	up := message{wmKeyUp, runtime.KeyEnter, enterScan}
	cr := message{wmChar, '\r', enterScan}
	start := message{kind: wmImeStartComposition}
	end := message{kind: wmImeEndComposition}
	for _, tt := range []struct {
		name     string
		messages []message
		want     int
	}{
		{"character only", []message{cr}, 1},
		{"IME character only", []message{{wmImeChar, '\r', enterScan}}, 1},
		{"control enter character", []message{{wmChar, '\n', enterScan}}, 1},
		{"keydown and character", []message{down, cr, up}, 1},
		{"character after keyup", []message{down, up, cr}, 1},
		{"key repeat", []message{down, cr, down, cr, up}, 2},
		{"successive character messages", []message{cr, cr}, 2},
		{"IME confirmation", []message{start, down, end, cr, up, down, cr}, 1},
		{"IME character confirmation", []message{start, cr, end, cr}, 1},
		{"legacy IME confirmation", []message{start, {wmKeyDown, 0xe5, enterScan},
			{wmChar, '你', 0}, end, cr, up, down, cr}, 1},
		{"legacy IME character enter", []message{{wmKeyDown, 0xe5, enterScan}, cr}, 1},
		{"focus loss clears pairing", []message{down, {kind: wmKillFocus}, cr}, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var enters int
			h := &host{opts: Options{Key: func(key int, char rune, down, _, _, _ bool) {
				if down && (key == runtime.KeyEnter || char == '\r' || char == '\n') {
					if key != runtime.KeyEnter || char != 0 {
						t.Errorf("unnormalized enter: key=%d char=%q", key, char)
					}
					enters++
				}
			}}}
			for _, m := range tt.messages {
				h.handle(0, m.kind, m.value, m.lParam)
			}
			if enters != tt.want {
				t.Fatalf("got %d Enter events, want %d", enters, tt.want)
			}
		})
	}
}
