//go:build windows

package windows

import (
	"runtime"
	"syscall"
	"unsafe"

	"github.com/goedui/goed/ui/renderer"
)

func (h *host) setHover(v int) {
	if h.hover == v {
		return
	}
	h.hover = v
	h.syncFrame()
	h.requestFrame()
}

func (h *host) setPressed(v int) {
	if h.pressed == v {
		return
	}
	h.pressed = v
	h.syncFrame()
	h.requestFrame()
}

func (h *host) titleBarPx() int32 {
	height, _ := renderer.CaptionMetrics()
	return dipToPx(height, h.dpi)
}

func (h *host) captionBtnPx() int32 {
	_, width := renderer.CaptionMetrics()
	return dipToPx(width, h.dpi)
}

func (h *host) borderPx() int32 {
	return resizeBorderPx(uint32(h.dpi + 0.5))
}

func (h *host) hitFromLParam(lParam uintptr) uintptr {
	pt := point{x: signedLOWORD(lParam), y: signedHIWORD(lParam)}
	procScreenToClient.Call(h.hwnd, uintptr(unsafe.Pointer(&pt)))
	dpi := h.dpi
	if dpi <= 0 {
		dpi = 96
	}
	btnW := h.captionBtnPx()
	if h.opts.NoCaptionButtons {
		btnW = 0
	}
	return hitTest(pt.x, pt.y, int32(h.pixelW), int32(h.pixelH), h.borderPx(), h.titleBarPx(), btnW, h.maximized, h.opts.ClientHitTest, dpi)
}

func (h *host) clientDIP(lParam uintptr) (float32, float32) {
	dpi := h.dpi
	if dpi <= 0 {
		dpi = 96
	}
	return float32(signedLOWORD(lParam)) * 96 / dpi, float32(signedHIWORD(lParam)) * 96 / dpi
}

// clientDIPFromScreen 把「屏幕坐标」的 lParam 换成客户区 DIP。
// WM_MOUSEWHEEL 的 lParam 是屏幕坐标，与鼠标移动 / 按键消息不同；直接当客户区用
// 会让命中落到错位 —— 症状是「滚十几下才响应一次」（窗口贴着屏幕原点时才碰巧对上）。
func (h *host) clientDIPFromScreen(lParam uintptr) (float32, float32) {
	origin := point{} // 客户区 (0,0) 对应的屏幕坐标
	procClientToScreen.Call(h.hwnd, uintptr(unsafe.Pointer(&origin)))
	runtime.KeepAlive(origin)
	return wheelClientDIP(signedLOWORD(lParam), signedHIWORD(lParam), origin.x, origin.y, h.dpi)
}

// wheelClientDIP 由滚轮消息的屏幕坐标 + 客户区原点 + DPI 算出客户区 DIP；
// 单独抽出来是为了能测（把屏幕坐标当客户区用正是「滚轮时灵时不灵」的根因）。
func wheelClientDIP(screenX, screenY, originX, originY int32, dpi float32) (float32, float32) {
	if dpi <= 0 {
		dpi = 96
	}
	return float32(screenX-originX) * 96 / dpi, float32(screenY-originY) * 96 / dpi
}

func (h *host) emitPointer(x, y float32, down, click bool) {
	h.cursor.x, h.cursor.y = x, y
	h.cursor.inside = x >= 0 && y >= 0 && x < h.ctx.width && y < h.ctx.height
	if h.opts.Pointer != nil {
		h.opts.Pointer(x, y, down, click)
	}
	h.syncCursor(false)
	if click || down {
		h.requestFrame()
	}
}

// emitRightPointer 上报右键。
//
// 刻意**不动 h.pointerDown**：左键按住拖动（编辑器拖选）与右键是两条互不相干的通道，
// 右键按下不能把左键的按下状态搅了，否则拖选中途点右键会当场断掉；也不 SetCapture
// —— 菜单开在按下那一刻，不需要后续移动事件。
func (h *host) emitRightPointer(x, y float32, down bool) {
	if h.opts.RightPointer != nil {
		h.opts.RightPointer(x, y, down)
	}
	if down {
		h.requestFrame()
	}
}

func (h *host) emitKey(key int, char rune, down bool) {
	if h.opts.Key == nil {
		return
	}
	ctrl := keyDown(vkControl)
	shift := keyDown(vkShift)
	alt := keyDown(vkMenu)
	h.opts.Key(key, char, down, ctrl, shift, alt)
	h.requestFrame()
}

func (h *host) trackClientLeave() {
	if h.clientTracking {
		return
	}
	tme := trackMouseEvent{
		dwFlags:   tmeLeave,
		hwndTrack: h.hwnd,
	}
	tme.cbSize = uint32(unsafe.Sizeof(tme))
	procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
	runtime.KeepAlive(tme)
	h.clientTracking = true
}

func (h *host) trackNCLeave() {
	if h.tracking {
		return
	}
	tme := trackMouseEvent{
		dwFlags:   tmeLeave | tmeNonClient,
		hwndTrack: h.hwnd,
	}
	tme.cbSize = uint32(unsafe.Sizeof(tme))
	procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
	runtime.KeepAlive(tme)
	h.tracking = true
}

// clientSize 返回当前客户区逻辑尺寸（DIP）。
func (h *host) clientSize() (int, int, bool) {
	if h.hwnd == 0 {
		return 0, 0, false
	}
	dpi := h.dpi
	if dpi <= 0 {
		dpi = 96
	}
	w := int(float32(h.pixelW)*96/dpi + 0.5)
	ht := int(float32(h.pixelH)*96/dpi + 0.5)
	if w < 1 || ht < 1 {
		return 0, 0, false
	}
	return w, ht, true
}

// dipToPixels 把逻辑尺寸（DIP）换算成物理像素。dpi <= 0 时按 96 处理；
// 单独抽出来是为了能测（高 DPI 下少乘一次缩放，窗口就小一圈）。
func dipToPixels(dip float32, dpi float32) int32 {
	if dpi <= 0 {
		dpi = 96
	}
	v := dip * dpi / 96
	if v < 1 {
		return 1
	}
	return int32(v + 0.5)
}

// pixelsToDIP 把物理像素换算回逻辑尺寸（DIP）。
func pixelsToDIP(px uint32, dpi float32) int32 {
	if dpi <= 0 {
		dpi = 96
	}
	return int32(float32(px)*96/dpi + 0.5)
}

// fitToScreen 把窗口左上角夹到屏幕内，保证 w x h 的窗口至少有一部分可见。
// 缩小窗口时若左上角在右下边，不夹的话窗口会直接跑到屏幕外看不见。
func fitToScreen(x, y, w, h, screenW, screenH int32) (int32, int32) {
	if maxX := screenW - w; x > maxX {
		x = maxX
	}
	if maxY := screenH - h; y > maxY {
		y = maxY
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return x, y
}

// setClientSize 把客户区改成逻辑尺寸 w x h（DIP），窗口左上角保持不动。
//
// 用「客户区矩形」反推窗口矩形，而不是直接 SetWindowPos 到某个猜测尺寸：非客户区
// 大小由 WM_NCCALCSIZE 自己决定（自定义标题栏把它去掉了），按客户区算才不差标题栏高度。
func (h *host) setClientSize(w, ht int) bool {
	if h.hwnd == 0 || w <= 0 || ht <= 0 {
		return false
	}
	dpi := windowDPI(h.hwnd)
	pxW := dipToPixels(float32(w), float32(dpi))
	pxH := dipToPixels(float32(ht), float32(dpi))
	var win, cli rect
	if r, _, _ := procGetWindowRect.Call(h.hwnd, uintptr(unsafe.Pointer(&win))); r == 0 {
		return false
	}
	if r, _, _ := procGetClientRect.Call(h.hwnd, uintptr(unsafe.Pointer(&cli))); r == 0 {
		return false
	}
	// 非客户区尺寸 = 窗口矩形 - 客户区矩形，缩放时保持不变。
	nw := (win.right - win.left) - (cli.right - cli.left)
	nh := (win.bottom - win.top) - (cli.bottom - cli.top)
	// 屏幕边缘不越界，免得缩小后再也看不见窗口。
	sw, _, _ := procGetSystemMetrics.Call(smCxScreen)
	sh, _, _ := procGetSystemMetrics.Call(smCyScreen)
	x, y := fitToScreen(win.left, win.top, pxW+nw, pxH+nh, int32(sw), int32(sh))
	r, _, _ := procSetWindowPos.Call(
		h.hwnd, 0,
		uintptr(x), uintptr(y),
		uintptr(pxW+nw), uintptr(pxH+nh),
		swpNoZOrder|swpNoActivate,
	)
	if r == 0 {
		return false
	}
	// WM_SIZE 里已经跟过一遍；这里重采是因为 DWM 的边框重算可能晚一拍，
	// 保证 ctx 尺寸与 rt 一致。
	h.syncClientSize()
	h.requestFrame()
	return true
}

func (h *host) syncClientSize() {
	h.ctx.retained = false
	if h.hwnd == 0 {
		return
	}
	var rc rect
	procGetClientRect.Call(h.hwnd, uintptr(unsafe.Pointer(&rc)))
	w := uint32(rc.right - rc.left)
	ht := uint32(rc.bottom - rc.top)
	if w == 0 || ht == 0 {
		return
	}
	oldDPI := h.dpi
	h.pixelW, h.pixelH = w, ht
	h.dpi = float32(windowDPI(h.hwnd))
	if h.dpi <= 0 {
		h.dpi = 96
	}
	h.ctx.width = float32(w) * 96 / h.dpi
	h.ctx.height = float32(ht) * 96 / h.dpi
	h.ctx.dpi = h.dpi
	zoomed, _, _ := procIsZoomed.Call(h.hwnd)
	h.maximized = zoomed != 0
	h.syncFrame()
	if h.rt == 0 {
		return
	}
	if oldDPI != h.dpi {
		h.releaseTarget()
		return
	}
	size := d2d1SizeU{width: w, height: ht}
	hr, _, _ := syscall.SyscallN(
		h.rt.slot(idxResize),
		uintptr(h.rt),
		uintptr(unsafe.Pointer(&size)),
	)
	runtime.KeepAlive(size)
	if hresult(hr).failed() {
		h.releaseTarget()
	}
}
