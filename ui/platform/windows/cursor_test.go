//go:build windows

package windows

import (
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

func TestNativeButtonCursor(t *testing.T) {
	withDWrite(t, func(com) {
		getCursor := modUser32.NewProc("GetCursor")
		previous, _, _ := getCursor.Call()
		defer procSetCursor.Call(previous)
		button := runtime.H("button", runtime.Props{})
		button.X, button.Y, button.W, button.H = 10, 60, 100, 40
		tree := []*runtime.VNode{button}
		var hits []runtime.Hit
		h := &host{opts: Options{
			Title: "goed-cursor-test", Width: 320, Height: 240,
			HandCursor: func(x, y float32) bool { return runtime.HandCursor(hits, x, y) },
			Paint:      func(renderer.Context) { hits = runtime.CollectCursorHits(tree) },
		}}
		defer h.dispose()
		if err := h.create(); err != nil {
			t.Fatal(err)
		}
		h.paint()
		assertCursor := func(id uintptr) {
			t.Helper()
			got, _, _ := getCursor.Call()
			if want := loadCursor(id); got != want || want == 0 {
				t.Fatalf("cursor = %#x, want %#x (id %d)", got, want, id)
			}
		}
		procSetCursor.Call(loadCursor(idcArrow))
		h.emitPointer(20, 70, false, false)
		assertCursor(idcHand)
		h.emitPointer(200, 150, false, false)
		assertCursor(idcArrow)
		h.emitPointer(20, 70, false, false)
		assertCursor(idcHand)
		button.Attrs["disabled"] = true
		h.paint()
		assertCursor(idcArrow)
		delete(button.Attrs, "disabled")
		h.paint()
		assertCursor(idcHand)
		tree = nil
		h.paint()
		assertCursor(idcArrow)
		// A non-client resize cursor must survive later application paints.
		tree = []*runtime.VNode{button}
		h.paint()
		const idcSizeWE = 32644
		h.handle(h.hwnd, wmSetCursor, h.hwnd, htLeft|wmMouseMove<<16)
		assertCursor(idcSizeWE)
		h.paint()
		assertCursor(idcSizeWE)
		// Repeated WM_SETCURSOR must restore the hand after the OS resets it.
		h.cursor.x, h.cursor.y, h.cursor.inside = 20, 70, true
		h.syncCursor(true)
		assertCursor(idcHand)
		h.opts.Cursor = func(x, y float32) runtime.CursorShape { return runtime.CursorAt(hits, x, y) }
		for _, tag := range []string{"input", "textarea"} {
			input := runtime.H(tag, runtime.Props{})
			input.X, input.Y, input.W, input.H = 140, 60, 100, 40
			tree = []*runtime.VNode{button, input}
			h.paint()
			h.emitPointer(150, 70, false, false)
			assertCursor(idcIBeam)
			input.Attrs["disabled"] = true
			h.paint()
			assertCursor(idcArrow)
			delete(input.Attrs, "disabled")
			h.paint()
			assertCursor(idcIBeam)
			h.emitPointer(20, 70, false, false)
			assertCursor(idcHand)
			h.emitPointer(20, 150, false, false)
			assertCursor(idcArrow)
		}
		h.emitPointer(20, 70, false, false)
		procSetCursor.Call(loadCursor(idcArrow))
		h.syncCursor(true)
		assertCursor(idcHand)
	})
}
