//go:build windows

package app

import (
	"fmt"
	"testing"
	"time"
	"unsafe"

	"github.com/goedui/goed/ui/components"
	"github.com/goedui/goed/ui/platform"
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

func TestSmoothWheelFramesKeepTreeAndRefreshClickTargets(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a native window")
	}
	const id = "native-smooth-list"
	components.ResetScroll(id)
	t.Cleanup(func() { components.ResetScroll(id) })
	var renders, intermediate int
	clicked := -1
	root := runtime.Component(func(*runtime.SetupContext) func() *runtime.VNode {
		return func() *runtime.VNode {
			renders++
			var rows []*runtime.VNode
			for i := 0; i < 100; i++ {
				index := i
				rows = append(rows, components.Button(runtime.Props{ID: fmt.Sprintf("smooth-row-%d", i),
					Style: runtime.Style{Height: 30}, OnClick: func() { clicked = index }}, "row"))
			}
			return components.Scroll(runtime.Props{ID: id, Style: runtime.Style{Flex: 1}}, rows)
		}
	})
	started, clickedOnce := false, false
	var startedAt time.Time
	var offsetAtClick float32
	var watchdog *time.Timer
	t.Cleanup(func() {
		if watchdog != nil {
			watchdog.Stop()
		}
	})
	testPaint = func(renderer.Context) {
		offset := components.ScrollOffset(id)
		if !started {
			started, startedAt = true, time.Now()
			hwnd := platform.HWND
			watchdog = time.AfterFunc(4*time.Second, func() { procSendMessageW.Call(hwnd, testWMClose, 0, 0) })
			dpi, _, _ := procGetDpi.Call(platform.HWND)
			if dpi == 0 {
				dpi = 96
			}
			point := struct{ x, y int32 }{int32(80 * dpi / 96), int32(62 * dpi / 96)}
			// WM_MOUSEWHEEL coordinates are screen pixels.
			procClientToScreen := testUser32.NewProc("ClientToScreen")
			procClientToScreen.Call(platform.HWND, uintptr(unsafe.Pointer(&point)))
			lp := uintptr(uint32(uint16(point.x)) | uint32(uint16(point.y))<<16)
			procSendMessageW.Call(platform.HWND, 0x020A, uintptr(uint32(0xFF88)<<16), lp)
			return
		}
		if offset > 0 && offset < 72 {
			intermediate++
		}
		if !clickedOnce && offset == 72 {
			clickedOnce, offsetAtClick = true, offset
			// offset=72 + (47 - titleBar 32) = 87 -> row 2 (60..90)
			clickClient(80, 47)
			platform.CloseWindow()
		}
		if time.Since(startedAt) > 3*time.Second {
			platform.CloseWindow()
		}
	}
	t.Cleanup(func() { testPaint = nil })
	if err := CreateApp(root).Size(360, 250).SmoothScrolling(true).Run(); err != nil {
		t.Fatal(err)
	}
	if intermediate < 2 || offsetAtClick != 72 || clicked != 2 {
		t.Fatalf("intermediate=%d final=%v clicked=%d; animation or hit refresh failed", intermediate, offsetAtClick, clicked)
	}
	if renders != 1 {
		t.Fatalf("wheel animation rebuilt the tree %d times", renders)
	}
}
