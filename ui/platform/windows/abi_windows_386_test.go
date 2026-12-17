//go:build windows && 386

package windows

import (
	"math"
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/goedui/goed/ui/renderer"
)

func TestCreateBitmapPassesSizeByValue386(t *testing.T) {
	pixels := make([]byte, 3*2*4)
	called := false
	var vt [5]uintptr
	vt[idxCreateBitmap] = syscall.NewCallback(func(this, width, height, data, pitch, props, out uintptr) uintptr {
		called = true
		if width != 3 || height != 2 || data != uintptr(unsafe.Pointer(&pixels[0])) || pitch != 12 || props == 0 || out == 0 {
			t.Errorf("invalid CreateBitmap arguments: size=%dx%d data=%#x pitch=%d props=%#x out=%#x", width, height, data, pitch, props, out)
			return 0x80070057
		}
		*(*com)(unsafe.Pointer(out)) = 123
		return 0
	})
	rt := struct{ vt *uintptr }{&vt[0]}
	ctx := d2dContext{rt: com(uintptr(unsafe.Pointer(&rt))), dpi: 96}
	if bitmap := ctx.createBitmap(3, 2, pixels); !called || bitmap != 123 {
		t.Fatalf("CreateBitmap failed: called=%t bitmap=%v", called, bitmap)
	}
	runtime.KeepAlive(rt)
	runtime.KeepAlive(vt)
}

func TestDrawLinePassesPointsByValue386(t *testing.T) {
	called := false
	var rtVT [16]uintptr
	rtVT[idxDrawLine] = syscall.NewCallback(func(this, x1, y1, x2, y2, brush, width, style uintptr) uintptr {
		called = true
		want := [5]float32{1, 2, 3, 4, 5}
		got := [5]uintptr{x1, y1, x2, y2, width}
		for i, value := range want {
			if got[i] != uintptr(math.Float32bits(value)) {
				t.Errorf("DrawLine argument %d = %#x, want %v", i, got[i], value)
			}
		}
		if brush == 0 || style != 0 {
			t.Errorf("invalid DrawLine brush/style: %#x/%#x", brush, style)
		}
		return 0
	})
	var brushVT [9]uintptr
	brushVT[idxBrushSetColor] = syscall.NewCallback(func(this, color uintptr) uintptr { return 0 })
	rt := struct{ vt *uintptr }{&rtVT[0]}
	brush := struct{ vt *uintptr }{&brushVT[0]}
	ctx := d2dContext{rt: com(uintptr(unsafe.Pointer(&rt))), brush: com(uintptr(unsafe.Pointer(&brush)))}
	ctx.DrawLine(1, 2, 3, 4, renderer.RGB(10, 20, 30), 5)
	if !called {
		t.Fatal("DrawLine was not called")
	}
	runtime.KeepAlive(rt)
	runtime.KeepAlive(rtVT)
	runtime.KeepAlive(brush)
	runtime.KeepAlive(brushVT)
}

func TestGeometrySinkPassesPointsByValue386(t *testing.T) {
	beginCalled, lineCalled, endCalled := false, false, false
	var vt [11]uintptr
	vt[idxSinkBeginFigure] = syscall.NewCallback(func(this, x, y, mode uintptr) uintptr {
		beginCalled = true
		if x != uintptr(math.Float32bits(1)) || y != uintptr(math.Float32bits(2)) || mode != d2d1FigureBeginFilled {
			t.Errorf("invalid BeginFigure arguments: x=%#x y=%#x mode=%#x", x, y, mode)
		}
		return 0
	})
	vt[idxSinkAddLine] = syscall.NewCallback(func(this, x, y uintptr) uintptr {
		lineCalled = true
		if x != uintptr(math.Float32bits(3)) || y != uintptr(math.Float32bits(4)) {
			t.Errorf("invalid AddLine arguments: x=%#x y=%#x", x, y)
		}
		return 0
	})
	vt[idxSinkEndFigure] = syscall.NewCallback(func(this, mode uintptr) uintptr {
		endCalled = true
		return 0
	})
	sink := struct{ vt *uintptr }{&vt[0]}
	fillSink(com(uintptr(unsafe.Pointer(&sink))), []renderer.StrokePoint{{X: 1, Y: 2}, {X: 3, Y: 4}}, false)
	if !beginCalled || !lineCalled || !endCalled {
		t.Fatalf("missing geometry calls: begin=%t line=%t end=%t", beginCalled, lineCalled, endCalled)
	}
	runtime.KeepAlive(sink)
	runtime.KeepAlive(vt)
}
