//go:build windows

package windows_test

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/goedui/goed/ui/components"
	"github.com/goedui/goed/ui/platform/windows"
	"github.com/goedui/goed/ui/renderer"
	uiruntime "github.com/goedui/goed/ui/runtime"
)

func TestNativeTextareaEnterMessages(t *testing.T) {
	user32 := syscall.NewLazyDLL("user32.dll")
	send := user32.NewProc("SendMessageW")
	getState := user32.NewProc("GetKeyboardState")
	setState := user32.NewProc("SetKeyboardState")
	var hwnd uintptr
	var post func(func())
	var closeWindow func()
	var tree []*uiruntime.VNode
	var tested bool
	previous := uiruntime.FocusedID()
	t.Cleanup(func() { uiruntime.SetFocus(previous) })
	err := windows.Run(windows.Options{
		Title: "goed-keyboard-test", Width: 320, Height: 240,
		BindHWND:    func(v uintptr) { hwnd = v },
		BindPost:    func(fn func(func())) { post = fn },
		CloseWindow: func(fn func()) { closeWindow = fn },
		Key: func(key int, char rune, down, ctrl, shift, alt bool) {
			e := uiruntime.KeyEvent{Key: key, Char: char, Down: down, Ctrl: ctrl, Shift: shift, Alt: alt}
			if !down {
				uiruntime.DispatchKeyUp(tree, e)
				return
			}
			uiruntime.DispatchKey(tree, e)
		},
		Composition: func(text string, cursor int) bool {
			return uiruntime.DispatchComposition(tree, text, cursor)
		},
		Paint: func(renderer.Context) {
			if tested {
				return
			}
			tested = true
			defer func() { post(closeWindow) }()
			var saved [256]byte
			if ok, _, err := getState.Call(uintptr(unsafe.Pointer(&saved[0]))); ok == 0 {
				t.Errorf("GetKeyboardState: %v", err)
				return
			}
			defer func() {
				setState.Call(uintptr(unsafe.Pointer(&saved[0])))
				runtime.KeepAlive(saved)
			}()
			for _, tt := range []struct {
				name      string
				charOnly  bool
				imeChar   bool
				legacy    bool
				shift     bool
				ctrl      bool
				composing bool
				want      string
				submits   int
			}{
				{name: "standard Enter", want: "任务", submits: 1},
				{name: "character Enter", charOnly: true, want: "任务", submits: 1},
				{name: "legacy IME Enter", charOnly: true, imeChar: true, want: "任务", submits: 1},
				{name: "Shift Enter", shift: true, want: "任务\n"},
				{name: "character Shift Enter", charOnly: true, shift: true, want: "任务\n"},
				{name: "Ctrl Enter", ctrl: true, want: "任务", submits: 1},
				{name: "character Ctrl Enter", charOnly: true, ctrl: true, want: "任务", submits: 1},
				{name: "confirm IME candidate", composing: true, want: "任务"},
				{name: "confirm legacy IME candidate", composing: true, legacy: true, imeChar: true, want: "任务"},
			} {
				const id = "native-enter-textarea"
				components.ResetInputState(id)
				value, submissions := "任务", 0
				n := components.Textarea(uiruntime.Props{
					ID: id, Value: value,
					OnInput: func(v string) { value = v },
					OnSubmit: func(v string) {
						submissions++
						if v != "任务" {
							t.Errorf("%s: submitted %q", tt.name, v)
						}
					},
				})
				tree = []*uiruntime.VNode{n}
				uiruntime.SetFocus(id)
				var keys [256]byte
				if tt.shift {
					keys[0x10] = 0x80
				}
				if tt.ctrl {
					keys[0x11] = 0x80
				}
				if ok, _, err := setState.Call(uintptr(unsafe.Pointer(&keys[0]))); ok == 0 {
					t.Errorf("SetKeyboardState: %v", err)
					return
				}
				runtime.KeepAlive(keys)
				if tt.composing {
					send.Call(hwnd, 0x010d, 0, 0) // WM_IME_STARTCOMPOSITION
				}
				if !tt.charOnly {
					key := uintptr(0x0d)
					if tt.legacy {
						key = 0xe5
					}
					send.Call(hwnd, 0x0100, key, 0x1c<<16)
				}
				if tt.composing {
					send.Call(hwnd, 0x010e, 0, 0) // WM_IME_ENDCOMPOSITION
				}
				char := uintptr('\r')
				if tt.ctrl {
					char = '\n'
				}
				msg := uintptr(0x0102) // WM_CHAR
				if tt.imeChar {
					msg = 0x0286 // WM_IME_CHAR goes through DefWindowProc.
				}
				send.Call(hwnd, msg, char, 0x1c<<16)
				send.Call(hwnd, 0x0101, 0x0d, 0x1c<<16)
				if value != tt.want || submissions != tt.submits {
					t.Errorf("%s: value=%q submissions=%d, want %q / %d", tt.name, value, submissions, tt.want, tt.submits)
				}
				if tt.composing {
					send.Call(hwnd, 0x0100, 0x0d, 0x1c<<16)
					send.Call(hwnd, 0x0102, '\r', 0x1c<<16)
					send.Call(hwnd, 0x0101, 0x0d, 0x1c<<16)
					if submissions != 1 {
						t.Errorf("%s: next Enter submitted %d times, want 1", tt.name, submissions)
					}
				}
				components.ResetInputState(id)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !tested {
		t.Fatal("native keyboard checks did not run")
	}
}
