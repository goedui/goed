//go:build windows

package windows

import (
	"fmt"
	"log"
	"syscall"
)

func (h *host) ensureTarget() error {
	if h.rt != 0 {
		return nil
	}
	if h.hwnd == 0 || h.pixelW == 0 || h.pixelH == 0 {
		return fmt.Errorf("github.com/goedui/goed/ui: 窗口尚未就绪")
	}
	rt, err := createWindowTarget(h.d2d, h.hwnd, h.pixelW, h.pixelH, h.dpi, h.opts.SoftwareRendering)
	if err != nil {
		return err
	}
	brush, err := createSolidColorBrush(rt)
	if err != nil {
		release(rt)
		return err
	}
	h.rt = rt
	h.brush = brush
	h.ctx.rt = rt
	h.ctx.brush = brush
	h.ctx.retained = false
	return nil
}

func (h *host) paint() {
	if err := h.ensureTarget(); err != nil {
		log.Printf("ui: render target unavailable: %v", err)
		return
	}
	border := h.updateWindowBorder()
	syscall.SyscallN(h.rt.slot(idxBeginDraw), uintptr(h.rt))
	syscall.SyscallN(h.rt.slot(idxSetTextAntialiasMode), uintptr(h.rt), uintptr(d2d1TextAntialiasClearType))

	func() {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("ui: paint failed: %v", rec)
			}
		}()
		if h.opts.Paint != nil {
			h.opts.Paint(&h.ctx)
		}
	}()
	h.syncCursor(false)

	if border.A != 0 {
		h.paintWindowBorder(border)
	}
	hr, _, _ := syscall.SyscallN(h.rt.slot(idxEndDraw), uintptr(h.rt), 0, 0)
	if hresult(hr).failed() {
		retry, report := h.renderFailures.record(uint32(hr))
		if report {
			log.Printf("ui: EndDraw failed: HRESULT=0x%08X; retry=%t; color fonts=%t",
				uint32(hr), retry, h.ctx.textOptions&d2dDrawTextEnableColorFont != 0)
		}
		h.releaseTarget()
		if retry && h.hwnd != 0 {
			procInvalidateRect.Call(h.hwnd, 0, 0)
		}
		return
	}
	if h.renderFailures.consecutive != 0 {
		h.renderFailures.record(0)
	}
	h.ctx.retained = h.opts.SoftwareRendering
	if !h.firstPaint {
		h.firstPaint = true
		log.Printf("ui: first frame presented (%dx%d, dpi=%.0f)", h.pixelW, h.pixelH, h.dpi)
	}
}

func (h *host) releaseTarget() {
	h.ctx.releaseStroke()
	h.ctx.releaseShadows()
	h.ctx.releaseImages()
	if h.brush != 0 {
		release(h.brush)
		h.brush = 0
		h.ctx.brush = 0
	}
	if h.rt != 0 {
		release(h.rt)
		h.rt = 0
		h.ctx.rt = 0
	}
}
