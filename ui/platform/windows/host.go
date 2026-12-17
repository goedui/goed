//go:build windows

package windows

import (
	"fmt"
	"log"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/goedui/goed/ui/renderer"
	uiruntime "github.com/goedui/goed/ui/runtime"
)

// Options 描述 Direct2D 宿主窗口。
type Options struct {
	Title             string
	Width             int
	Height            int
	Dark              bool
	DarkMode          func() bool
	NoWindowBorder    bool
	SoftwareRendering bool
	Icon16            []byte
	Icon32            []byte
	Paint             func(ctx renderer.Context)
	Pointer           func(x, y float32, down, click bool)
	HandCursor        func(x, y float32) bool
	Cursor            uiruntime.CursorQuery
	// RightPointer 报告右键（WM_RBUTTONDOWN / UP），与 platform.Options 同名同义。
	RightPointer  func(x, y float32, down bool)
	MiddlePointer func(x, y float32)
	Key           func(key int, char rune, down, ctrl, shift, alt bool)
	Wheel         func(x, y, delta float32)
	CtrlWheel     func(x, y, delta float32)
	// Composition 报告输入法组合串（预编辑）：text 为组合中的文本，
	// cursor 为组合串内的字符偏移。返回 true 表示应用自己绘制组合串。
	Composition func(text string, cursor int) bool
	// Caret 报告当前焦点的光标矩形（客户区 DIP），用来定位输入法候选窗。
	Caret func() (x, y, w, h float32, ok bool)
	// ClientHitTest 报告标题栏区里的某个点是不是应用自己的可点击控件（客户区 DIP）。
	// 非 nil 时标题栏区不再整条判成 HTCAPTION，见 hitTest。nil = 不占用。
	ClientHitTest func(x, y float32) bool
	// NoCaptionButtons 为 true 时顶部条右侧不再保留最小化 / 最大化 / 关闭
	// 三块系统命中区，见 platform.Options.NoCaptionButtons。
	NoCaptionButtons bool
	// DropFiles 报告用户从资源管理器拖进窗口的文件路径。nil 表示不接受拖入。
	DropFiles func(paths []string)
	// Close 返回 false 时吞掉这次关闭，窗口留着。nil 表示照常关。
	Close            func() bool
	BindRequestFrame func(fn func())
	BindPost         func(fn func(func()))
	BindHWND         func(hwnd uintptr)
	FrameUpdate      func(maximized, active bool, hover, pressed int)
	// 以下几个回调都由平台层注入（宿主不认识平台层）：SetWindowTitle 运行期改标题；
	// SetWindowSize / GetWindowSize / ToggleMaximize 把对应能力交出去，平台层负责
	// 把 fn 投递回 UI 线程、宿主只执行；UIThreadID 建窗后回报宿主线程 id。
	SetWindowTitle func(title string)
	SetWindowSize  func(fn func(w, h int) bool)
	GetWindowSize  func(fn func() (w, h int, ok bool))
	ToggleMaximize func(fn func() bool)
	CloseWindow    func(fn func())
	UIThreadID     func(id uint32)
}

var (
	wndProcCallback = syscall.NewCallback(wndProc)
	hosts           = map[uintptr]*host{}
	creating        *host
	postedMu        sync.Mutex
	postedSeq       uintptr
	posted          = map[uintptr]func(){}
)

type host struct {
	opts Options
	// hwndMu 保护 hwnd：UI 线程在创建 / 销毁时写，后台 goroutine 经
	// requestFrame / post 读（光标闪烁、动画、业务侧跨线程投递）。不加锁就是
	// 「后台读、UI 线程写」，-race 判数据竞争；只有这两条跨 goroutine 路径要锁。
	hwndMu sync.RWMutex
	hwnd   uintptr
	class  *uint16
	title  *uint16
	d2d    com
	dwrite com
	rt     com
	brush  com
	ctx    d2dContext
	pixelW uint32
	pixelH uint32
	// threadID 是建窗的 OS 线程 id（runtime.LockOSThread 钉住的那条）：
	// 消息循环、SetWindowPos、Direct2D 资源都只在这条线程上。
	threadID       uint32
	dpi            float32
	instance       uintptr
	maximized      bool
	active         bool
	border         windowBorder
	hover          int
	pressed        int
	tracking       bool
	clientTracking bool
	pointerDown    bool
	cursor         pointerCursor
	keyboard       keyboardState
	charHigh       uint16
	iconSm         uintptr
	iconBg         uintptr
	renderFailures renderFailureState
	firstPaint     bool
}

// Run 创建 DPI 感知窗口，用 Direct2D 绘制，并阻塞在消息循环直到窗口关闭。
func Run(opts Options) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	enableDPI()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if hresult(hr).failed() {
		return fmt.Errorf("github.com/goedui/goed/ui: CoInitializeEx 失败: %v", hresult(hr))
	}
	defer procCoUninitialize.Call()
	defer ReleaseFontFiles()

	if opts.Width <= 0 {
		opts.Width = 800
	}
	if opts.Height <= 0 {
		opts.Height = 600
	}
	if opts.Title == "" {
		opts.Title = "github.com/goedui/goed"
	}

	h := &host{opts: opts, active: true}
	if err := h.create(); err != nil {
		h.dispose()
		return err
	}
	defer h.dispose()

	if opts.BindRequestFrame != nil {
		opts.BindRequestFrame(h.requestFrame)
	}
	if opts.BindPost != nil {
		opts.BindPost(h.post)
	}
	if opts.BindHWND != nil {
		opts.BindHWND(h.hwnd)
	}
	if opts.SetWindowSize != nil {
		opts.SetWindowSize(h.setClientSize)
	}
	if opts.GetWindowSize != nil {
		opts.GetWindowSize(h.clientSize)
	}
	if opts.ToggleMaximize != nil {
		opts.ToggleMaximize(h.toggleMaximize)
	}
	if opts.CloseWindow != nil {
		opts.CloseWindow(h.closeWindow)
	}
	// 报上 UI 线程 id，平台层才知道哪些调用已在 UI 线程、哪些需要投递回来。
	if opts.UIThreadID != nil {
		opts.UIThreadID(h.threadID)
	}
	h.syncFrame()

	procShowWindow.Call(h.hwnd, swShow)
	procUpdateWindow.Call(h.hwnd)
	return h.loop()
}

func (h *host) create() error {
	var err error
	h.threadID = currentOSThreadID()
	h.d2d, err = d2d1CreateFactory()
	if err != nil {
		return err
	}
	h.dwrite, err = dwriteCreateFactory()
	if err != nil {
		return err
	}
	h.ctx.dwrite = h.dwrite
	colorFonts := supportsColorFonts(h.dwrite)
	h.ctx.textOptions = textDrawOptions(colorFonts)
	log.Printf("ui: DirectWrite ready (color fonts: %t)", colorFonts)
	// 工厂也交给上下文：圆角图片的遮罩几何体得用工厂建（见 DrawImageRounded）。
	h.ctx.d2d = h.d2d
	h.ctx.locale = userLocale()
	h.ctx.formats = make(map[formatKey]com)

	h.instance = moduleHandle()
	h.class = utf16Ptr("github.com/goedui/goed.ui.d2d.hwnd")
	h.title = utf16Ptr(h.opts.Title)

	classBig, classSmall := h.prepareIcons()
	wc := wndClassExW{
		style:         csHRedraw | csVRedraw,
		lpfnWndProc:   wndProcCallback,
		hInstance:     h.instance,
		hIcon:         classBig,
		hCursor:       loadCursor(idcArrow),
		lpszClassName: h.class,
		hIconSm:       classSmall,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(wc)
	if atom == 0 {
		if err != errorClassAlreadyExists {
			return fmt.Errorf("github.com/goedui/goed/ui: RegisterClassExW 失败: %v", err)
		}
	}

	dpi := systemDPI()
	h.dpi = float32(dpi)
	scale := h.dpi / 96
	clientW := int32(float32(h.opts.Width) * scale)
	clientH := int32(float32(h.opts.Height) * scale)
	if clientW < 1 {
		clientW = 1
	}
	if clientH < 1 {
		clientH = 1
	}

	// 保留 WS_OVERLAPPEDWINDOW（系统仍处理最小化 / 最大化 / 关闭）；视觉非客户区
	// 由 WM_NCCALCSIZE 去掉，改由自定义 TitleBar 绘制。
	style := uint32(wsOverlappedWindow | wsClipChildren | wsClipSiblings)
	winW, winH := clientW, clientH

	screenW, _, _ := procGetSystemMetrics.Call(smCxScreen)
	screenH, _, _ := procGetSystemMetrics.Call(smCyScreen)
	x := (int32(screenW) - winW) / 2
	y := (int32(screenH) - winH) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}

	creating = h
	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(h.class)),
		uintptr(unsafe.Pointer(h.title)),
		uintptr(style),
		uintptr(int32(x)),
		uintptr(int32(y)),
		uintptr(winW),
		uintptr(winH),
		0, 0, h.instance, 0,
	)
	creating = nil
	if hwnd == 0 {
		return fmt.Errorf("github.com/goedui/goed/ui: CreateWindowExW 失败: %v", err)
	}
	// 只有声明了 DropFiles 才接受拖入：开着 DragAcceptFiles 却没人处理，
	// 用户拖进来会看到一个「禁止」光标，比直接不接受更让人困惑。
	if h.opts.DropFiles != nil {
		EnableFileDrop(hwnd)
	}
	h.setHandle(hwnd)
	hosts[hwnd] = h
	h.applyDWM()
	h.applyIcons()
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpFrameChanged)
	h.syncClientSize()
	return h.ensureTarget()
}

func (h *host) applyDWM() {
	if h.hwnd == 0 {
		return
	}
	// 1px 顶边扩展，保留 DWM 阴影，同时让客户区盖住系统标题栏。
	m := margins{cyTopHeight: 1}
	procDwmExtendFrameIntoClientArea.Call(h.hwnd, uintptr(unsafe.Pointer(&m)))
	runtime.KeepAlive(m)

	dark := int32(0)
	if h.opts.Dark {
		dark = 1
	}
	procDwmSetWindowAttribute.Call(h.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)
	procDwmSetWindowAttribute.Call(h.hwnd, dwmwaUseImmersiveDarkMode19, uintptr(unsafe.Pointer(&dark)), 4)
	pref := int32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(h.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&pref)), 4)
	runtime.KeepAlive(dark)
	runtime.KeepAlive(pref)
	h.updateWindowBorder()
}

func (h *host) loop() error {
	var m winMsg
	for {
		ret, _, err := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(ret) {
		case -1:
			return fmt.Errorf("github.com/goedui/goed/ui: GetMessageW 失败: %v", err)
		case 0:
			return nil
		default:
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}

// handleID 读窗口句柄，**可跨 goroutine 调用**（见 host.hwndMu）：requestFrame /
// post 会被后台循环和别的线程调到，那时 UI 线程可能正在销毁窗口。
func (h *host) handleID() uintptr {
	h.hwndMu.RLock()
	v := h.hwnd
	h.hwndMu.RUnlock()
	return v
}

// setHandle 写窗口句柄：只在创建与销毁时调用（都在 UI 线程上）。
func (h *host) setHandle(v uintptr) {
	h.hwndMu.Lock()
	h.hwnd = v
	h.hwndMu.Unlock()
}

func (h *host) requestFrame() {
	if id := h.handleID(); id != 0 {
		procInvalidateRect.Call(id, 0, 0)
	}
}

func (h *host) post(fn func()) {
	id := h.handleID()
	if fn == nil || id == 0 {
		return
	}
	postedMu.Lock()
	seq := postedSeq
	postedSeq++
	posted[seq] = fn
	postedMu.Unlock()
	procPostMessageW.Call(id, wmAppPost, uintptr(seq), 0)
}

func (h *host) syncFrame() {
	if h.opts.FrameUpdate != nil {
		h.opts.FrameUpdate(h.maximized, h.active, h.hover, h.pressed)
	}
}

func (h *host) dispose() {
	h.releaseTarget()
	h.releaseIcons()
	h.ctx.releaseFormats()
	if h.dwrite != 0 {
		release(h.dwrite)
		h.dwrite = 0
		h.ctx.dwrite = 0
	}
	if h.d2d != 0 {
		release(h.d2d)
		h.d2d = 0
	}
	if hwnd := h.handleID(); hwnd != 0 {
		h.setHandle(0)
		delete(hosts, hwnd)
		procDestroyWindow.Call(hwnd)
	}
}

func (h *host) handleNcCalcSize(wParam, lParam uintptr) uintptr {
	if lParam == 0 {
		return 0
	}
	var r *rect
	if wParam != 0 {
		r = &(*nccalcsizeParams)(unsafe.Pointer(lParam)).rgrc[0]
	} else {
		r = (*rect)(unsafe.Pointer(lParam))
	}
	zoomed, _, _ := procIsZoomed.Call(h.hwnd)
	if zoomed != 0 {
		b := h.borderPx()
		r.left += b
		r.top += b
		r.right -= b
		r.bottom -= b
	}
	return 0
}

func (h *host) closeWindow() {
	if h.hwnd != 0 {
		procPostMessageW.Call(h.hwnd, wmClose, 0, 0)
	}
}

func (h *host) toggleMaximize() bool {
	if h.hwnd == 0 {
		return false
	}
	h.runCaption(2)
	return true
}

func (h *host) runCaption(btn int) {
	switch btn {
	case 1:
		procShowWindow.Call(h.hwnd, swMinimize)
	case 2:
		if h.maximized {
			procShowWindow.Call(h.hwnd, swRestore)
		} else {
			procShowWindow.Call(h.hwnd, swMaximize)
		}
	case 3:
		procPostMessageW.Call(h.hwnd, wmClose, 0, 0)
	}
}
