//go:build windows

package windows

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/goedui/goed/ui/renderer"
)

// Includes native text submission and EndDraw, with cached fonts as in the app.
func BenchmarkNativeTextFrame(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if hresult(hr).failed() {
		b.Fatal(hresult(hr))
	}
	defer procCoUninitialize.Call()
	h := &host{opts: Options{Title: "goed-render-bench", Width: 1100, Height: 780, NoWindowBorder: true}}
	defer h.dispose()
	if err := h.create(); err != nil {
		b.Fatal(err)
	}
	benchmarkImmediateTarget(b, h)
	style := renderer.TextStyle{FontFamily: "Segoe UI, Microsoft YaHei UI", FontSize: 14, Color: renderer.RGB(220, 220, 220)}
	h.opts.Paint = func(ctx renderer.Context) {
		ctx.Clear(renderer.RGB(28, 28, 28))
		for row := 0; row < 60; row++ {
			ctx.DrawText("KooCode: streaming response, tool calls, 中文文本 🙂", 12, float32(row*12), 1000, 24, style)
		}
	}
	h.paint()
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		b.Fatal(err)
	}
	cpuTime := func() uint64 {
		var created, exited, kernel, user syscall.Filetime
		if err := syscall.GetProcessTimes(process, &created, &exited, &kernel, &user); err != nil {
			b.Fatal(err)
		}
		return (uint64(kernel.HighDateTime)<<32 | uint64(kernel.LowDateTime)) +
			(uint64(user.HighDateTime)<<32 | uint64(user.LowDateTime))
	}
	b.ReportAllocs()
	startCPU := cpuTime()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.paint()
	}
	b.StopTimer()
	b.ReportMetric(float64(cpuTime()-startCPU)*100/float64(b.N), "cpu-ns/op")
}

// Exclude monitor refresh waits from the comparison; production keeps VSync.
func benchmarkImmediateTarget(b *testing.B, h *host) {
	h.releaseTarget()
	props := d2d1RenderTargetProperties{
		pixelFormat: d2d1PixelFormat{format: dxgiFormatB8G8R8A8Unorm, alphaMode: d2d1AlphaModePremultiplied},
		dpiX:        h.dpi, dpiY: h.dpi,
	}
	window := d2d1HwndRenderTargetProperties{
		hwnd: h.hwnd, pixelSize: d2d1SizeU{width: h.pixelW, height: h.pixelH}, presentOptions: 2,
	}
	var rt com
	hr, _, _ := syscall.SyscallN(h.d2d.slot(idxFactoryCreateHwndRenderTarget), uintptr(h.d2d),
		uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&window)), uintptr(unsafe.Pointer(&rt)))
	runtime.KeepAlive(props)
	runtime.KeepAlive(window)
	if hresult(hr).failed() || rt == 0 {
		b.Fatal(hresult(hr))
	}
	h.rt, h.ctx.rt = rt, rt
	brush, err := createSolidColorBrush(rt)
	if err != nil {
		b.Fatal(err)
	}
	h.brush, h.ctx.brush = brush, brush
}
