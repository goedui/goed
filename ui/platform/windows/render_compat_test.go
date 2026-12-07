//go:build windows

package windows

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/goedui/goed/ui/renderer"
)

func TestColorFontsUnavailableOnLegacyFactory(t *testing.T) {
	vt := [...]uintptr{syscall.NewCallback(func(_, _, out uintptr) uintptr {
		*(*com)(unsafe.Pointer(out)) = 0
		return 0x80004002 // E_NOINTERFACE
	})}
	obj := struct{ vt *uintptr }{&vt[0]}
	if supportsColorFonts(com(uintptr(unsafe.Pointer(&obj)))) {
		t.Fatal("legacy DirectWrite must not enable color glyph drawing")
	}
	runtime.KeepAlive(obj)
	runtime.KeepAlive(vt)
}

func TestTextFormatWrappingCompatibility(t *testing.T) {
	for _, test := range []struct {
		name   string
		legacy bool
		fail   bool
	}{
		{name: "modern"},
		{name: "legacy", legacy: true},
		{name: "failure releases format", legacy: true, fail: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var wraps []uintptr
			releases := 0
			var formatVT [6]uintptr
			formatVT[idxRelease] = syscall.NewCallback(func(uintptr) uintptr {
				releases++
				return 0
			})
			formatVT[idxSetWordWrapping] = syscall.NewCallback(func(_ uintptr, mode uintptr) uintptr {
				wraps = append(wraps, mode)
				if test.fail || test.legacy && mode == dwriteWordWrappingCharacter {
					return 0x80070057 // E_INVALIDARG on Windows 7
				}
				return 0
			})
			format := struct{ vt *uintptr }{&formatVT[0]}
			var factoryVT [16]uintptr
			factoryVT[idxCreateTextFormat] = syscall.NewCallback(func(_, _, _, _, _, _, _, _, out uintptr) uintptr {
				*(*com)(unsafe.Pointer(out)) = com(uintptr(unsafe.Pointer(&format)))
				return 0
			})
			factory := struct{ vt *uintptr }{&factoryVT[0]}
			locale := []uint16{0}
			got, err := createTextFormat(com(uintptr(unsafe.Pointer(&factory))), utf16Ptr("Segoe UI"), 16, 400, 0, &locale[0])
			if test.fail {
				if err == nil || got != 0 || releases != 1 {
					t.Fatalf("failed format leaked: got=%v err=%v releases=%d", got, err, releases)
				}
			} else if err != nil || got != com(uintptr(unsafe.Pointer(&format))) || releases != 0 {
				t.Fatalf("valid text format lost: got=%v err=%v releases=%d", got, err, releases)
			}
			if len(wraps) == 0 || wraps[0] != dwriteWordWrappingCharacter {
				t.Fatalf("modern word wrapping changed: %v", wraps)
			}
			if test.legacy && (len(wraps) != 2 || wraps[1] != dwriteWordWrappingWrap) || !test.legacy && len(wraps) != 1 {
				t.Fatalf("unexpected fallback calls: %v", wraps)
			}
			runtime.KeepAlive(factory)
			runtime.KeepAlive(factoryVT)
			runtime.KeepAlive(format)
			runtime.KeepAlive(formatVT)
		})
	}
}

func TestNativeTextDrawingWithDetectedCapabilities(t *testing.T) {
	withDWrite(t, func(_ com) {
		h := &host{opts: Options{Title: "goed-compat-test", Width: 320, Height: 240, NoWindowBorder: true}}
		defer h.dispose()
		if err := h.create(); err != nil {
			t.Fatal(err)
		}
		nativeOptions := h.ctx.textOptions
		h.opts.Paint = func(ctx renderer.Context) {
			ctx.Clear(renderer.RGB(25, 25, 25))
			ctx.DrawText("KooCode 中文 🙂", 8, 8, 300, 40, renderer.TextStyle{
				FontFamily: "Segoe UI, Microsoft YaHei UI", FontSize: 16, Color: renderer.RGB(240, 240, 240),
			})
		}
		for _, options := range []uintptr{textDrawOptions(false), nativeOptions} {
			h.ctx.textOptions = options
			h.firstPaint = false
			h.paint()
			if !h.firstPaint || h.renderFailures.consecutive != 0 {
				t.Fatalf("text drawing failed with options %#x: %+v", options, h.renderFailures)
			}
		}
		t.Logf("native text options: %#x", nativeOptions)
	})
}

func TestNativePermanentDrawFailureDoesNotInvalidate(t *testing.T) {
	withDWrite(t, func(_ com) {
		h := &host{opts: Options{Title: "goed-render-error-test", Width: 320, Height: 240, NoWindowBorder: true}}
		defer h.dispose()
		if err := h.create(); err != nil {
			t.Fatal(err)
		}
		// An unmatched pop produces a real, permanent Direct2D EndDraw failure.
		h.opts.Paint = func(ctx renderer.Context) { ctx.(*d2dContext).PopClip() }
		modUser32.NewProc("ValidateRect").Call(h.hwnd, 0)
		h.paint()
		if !hresult(h.renderFailures.last).failed() || h.renderFailures.last == d2dErrRecreateTarget || h.rt != 0 || h.firstPaint {
			t.Fatalf("expected permanent clip-stack failure: %+v", h.renderFailures)
		}
		if dirty, _, _ := modUser32.NewProc("GetUpdateRect").Call(h.hwnd, 0, 0); dirty != 0 {
			t.Fatal("permanent drawing error scheduled another WM_PAINT")
		}
		h.opts.Paint = func(ctx renderer.Context) { ctx.Clear(renderer.RGB(255, 255, 255)) }
		h.paint()
		if !h.firstPaint || h.renderFailures.consecutive != 0 {
			t.Fatal("a later valid frame failed to recover")
		}
	})
}
