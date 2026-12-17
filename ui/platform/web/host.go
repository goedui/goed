//go:build js && wasm

package web

import (
	"fmt"
	"strings"
	"syscall/js"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

// Options 描述浏览器宿主。字段与 ui/platform/windows 的 Options 一一对应，
// 由 ui/platform/run_js.go 装配；应用代码看不到这个结构。
type Options struct {
	Title      string
	Width      int
	Height     int
	Dark       bool
	Icon16     []byte
	Icon32     []byte
	Paint      func(ctx renderer.Context)
	Pointer    func(x, y float32, down, click bool)
	HandCursor func(x, y float32) bool
	Cursor     runtime.CursorQuery
	// RightPointer 报告右键，与 windows 宿主同名同义（见 platform.Options）。
	RightPointer    func(x, y float32, down bool)
	MiddlePointer   func(x, y float32)
	Key             func(key int, char rune, down, ctrl, shift, alt bool)
	Wheel           func(x, y, delta float32)
	CtrlWheel       func(x, y, delta float32)
	Pan             func(x, y, dx, dy float32) bool
	BeginPan        func(x, y float32) runtime.PanGesture
	ContextMenu     func(x, y float32) bool
	TouchDragTarget func(x, y float32) bool
	InputFocused    func() bool
	TextInput       func(text string) bool
	// Composition 报告输入法组合串（预编辑）。组合串的显示一律由焦点控件自己画：
	// 浏览器没有 IMM32 那种让宿主决定画不画内联组合串的机制，隐藏 textarea 里本就
	// 看不见。返回值只做记录。
	Composition func(text string, cursor int) bool
	// Caret 报告当前焦点的光标矩形（DIP），宿主用它把隐藏 textarea 挪到光标
	// 旁边，输入法候选窗才会贴住光标而不是飘在左上角。
	Caret func() (x, y, w, h float32, ok bool)

	BindRequestFrame func(fn func())
	BindPost         func(fn func(func()))
	FrameUpdate      func(maximized, active bool, hover, pressed int)
	// SetWindowTitle 由平台层注入（web.SetDocumentTitle）。
	SetWindowTitle func(title string)
	// GetWindowSize 由平台层注入，宿主用它把「读画布尺寸」的能力交出去。
	GetWindowSize func(fn func() (w, h int, ok bool))

	// CanvasID 指定要挂载的 <canvas> id。空则用包级 CanvasID。
	CanvasID string
}

// CanvasID 是要挂载的 canvas 元素 id，默认 "app"（imgen/web/index.html 用的就是它）。
// 找不到就退到页面里第一个 <canvas>，再找不到就自己建一个铺满视口的。
// 做成包级变量而不是 platform.Options 的字段：「用哪个 canvas」只有本后端需要。
var CanvasID = "app"

// running 保住当前宿主不被回收：host 与它持有的 js.Func 互相引用，不挂一个
// 包级引用整个环就不可达（js.FuncOf 有全局表兜底，这里再钉一层，也挡住重复 Run）。
var running *host

type host struct {
	opts   Options
	canvas js.Value
	ctx2d  js.Value
	ctx    *canvasContext

	// pending 表示已经有一个 rAF 在排队。js/wasm 单线程，所有 goroutine
	// 都是协作式调度，这里不需要加锁。
	pending       bool
	geometryDirty bool
	observeSize   bool

	pointer     pointerGesture
	momentum    kineticScroll
	momentumPan runtime.PanGesture
	hovering    bool
	cursor      pointerCursor
	composing   bool
	viewport    viewportLayout
	imeCommit   compositionCommit

	textarea js.Value

	fnFrame       js.Func
	fnSize        js.Func
	fnDown        js.Func
	fnMove        js.Func
	fnUp          js.Func
	fnCancel      js.Func
	fnLeave       js.Func
	fnWheel       js.Func
	fnCtx         js.Func
	fnKeyDn       js.Func
	fnKeyUp       js.Func
	fnInput       js.Func
	fnBeforeInput js.Func
	fnCompS       js.Func
	fnCompU       js.Func
	fnCompE       js.Func
	fnPaste       js.Func
	fnCopy        js.Func
	fnBlur        js.Func
	fnFocus       js.Func
	fnFonts       js.Func
	fnVisibility  js.Func
}

// Run 把引擎挂到页面上的 canvas，然后**永不返回**——浏览器的生命周期由页面
// 决定（关标签页 / 刷新），没有「窗口消息循环退出」这个事件。
//
// 与 windows 后端的差异：
//   - 没有 HWND，platform.HWND 保持 0；
//   - Post 是同步直调（单线程，没有「投递到 UI 线程」这回事）；
//   - 没有 SetWindowSize（画布尺寸由页面布局决定），GetWindowSize 返回画布 CSS 尺寸。
func Run(opts Options) error {
	h, err := start(opts)
	if err != nil {
		return err
	}
	running = h

	// 主 goroutine 挂住。js/wasm 里所有事件回调都由 JS 事件循环驱动，
	// 主 goroutine 一旦返回，go.run 的 Promise 落地、整个实例就结束了。
	select {}
}

// start 把宿主装配好并请求第一帧，但不阻塞。
//
// 从 Run 拆出来是给后端自检用的（ui/platform/web/probe.go）：那里要真的起一个
// 宿主再灌合成事件，看回调到底收到了什么——而 Run 永不返回，之后没法接着做事。
func start(opts Options) (*host, error) {
	if running != nil {
		return nil, fmt.Errorf("github.com/goedui/goed/ui: web 宿主已经启动过了")
	}
	if opts.Paint == nil {
		return nil, fmt.Errorf("github.com/goedui/goed/ui: web 宿主缺少 Paint 回调")
	}
	doc := js.Global().Get("document")
	if !doc.Truthy() {
		return nil, fmt.Errorf("github.com/goedui/goed/ui: 没有 document，不能在非浏览器环境启动")
	}
	canvas := findCanvas(doc, opts.CanvasID)
	if !canvas.Truthy() {
		return nil, fmt.Errorf("github.com/goedui/goed/ui: 页面上找不到 <canvas>，也创建不出来")
	}
	ctx2d := canvas.Call("getContext", "2d")
	if !ctx2d.Truthy() {
		return nil, fmt.Errorf("github.com/goedui/goed/ui: canvas.getContext(\"2d\") 返回空")
	}
	h := &host{opts: opts, canvas: canvas, ctx2d: ctx2d, geometryDirty: true}
	h.ctx = newCanvasContext(canvas, ctx2d)

	h.setupViewport()
	h.makeTextarea(doc)
	if opts.SetWindowTitle != nil && strings.TrimSpace(doc.Get("title").String()) == "" {
		opts.SetWindowTitle(opts.Title)
	}
	if opts.BindRequestFrame != nil {
		opts.BindRequestFrame(h.requestFrame)
	}
	if opts.BindPost != nil {
		// js/wasm 只有一个线程：所有 goroutine 都跑在这条线程上，
		// 「投递到 UI 线程」与直接调用是同一件事（linux 后端的 stub 同理）。
		opts.BindPost(func(fn func()) {
			if fn != nil {
				fn()
			}
		})
	}
	if opts.GetWindowSize != nil {
		opts.GetWindowSize(h.windowSize)
	}
	if opts.FrameUpdate != nil {
		opts.FrameUpdate(false, true, 0, 0)
	}
	h.bind(doc)
	h.resize()
	h.requestFrame()
	return h, nil
}

// findCanvas 按 id → 第一个 canvas → 自己建一个 的顺序找挂载点。
func findCanvas(doc js.Value, id string) js.Value {
	if id == "" {
		id = CanvasID
	}
	if id != "" {
		if el := doc.Call("getElementById", id); el.Truthy() {
			if strings.EqualFold(el.Get("tagName").String(), "CANVAS") {
				return el
			}
		}
	}
	if el := doc.Call("querySelector", "canvas"); el.Truthy() {
		return el
	}
	body := doc.Get("body")
	if !body.Truthy() {
		return js.Null()
	}
	el := doc.Call("createElement", "canvas")
	el.Set("id", "app")
	el.Call("setAttribute", "data-goed-viewport", "window")
	st := el.Get("style")
	st.Set("display", "block")
	st.Set("width", "100vw")
	st.Set("height", "100vh")
	st.Set("outline", "none")
	body.Call("appendChild", el)
	return el
}

// makeTextarea 建一个 1x1、透明的 textarea 当键盘与输入法的落点。
//
// 必须是真可编辑元素：compositionstart / compositionupdate 只在可编辑元素上触发，
// 只监听 window 的 keydown 拿不到预编辑串，中文 / 日文输入就用不了。pointer-events:none
// 让它接不到点击（命中测试归 canvas），焦点由 canvas 的 pointerdown 主动给它。
func (h *host) makeTextarea(doc js.Value) {
	ta := doc.Call("createElement", "textarea")
	ta.Set("autocomplete", "off")
	ta.Set("autocapitalize", "off")
	ta.Set("autocorrect", "off")
	ta.Set("spellcheck", false)
	ta.Set("wrap", "off")
	ta.Set("tabIndex", -1)
	st := ta.Get("style")
	st.Set("position", "fixed")
	st.Set("left", "0px")
	st.Set("top", "0px")
	st.Set("width", "1px")
	st.Set("height", "1px")
	st.Set("padding", "0")
	st.Set("margin", "0")
	st.Set("border", "0")
	st.Set("outline", "none")
	st.Set("resize", "none")
	st.Set("overflow", "hidden")
	st.Set("whiteSpace", "pre")
	st.Set("background", "transparent")
	// 不用 opacity:0——部分浏览器会因此不给元素开输入法；透明文字 + 1px 见方
	// 效果一样，输入法照常工作。
	st.Set("color", "transparent")
	st.Set("caretColor", "transparent")
	st.Set("fontSize", "16px")
	st.Set("pointerEvents", "none")
	st.Set("zIndex", "1")
	doc.Get("body").Call("appendChild", ta)
	h.textarea = ta
	h.resetInputBuffer()
}

// ===== 帧循环 ==========================================================

// requestFrame 请求一次重绘。可以来自任意 goroutine（光标闪烁、加载动画这类
// 后台循环都这么调），单线程所以只是个布尔标记。
func (h *host) requestFrame() {
	if h.pending {
		return
	}
	h.pending = true
	js.Global().Call("requestAnimationFrame", h.fnFrame)
}

func (h *host) frame(_ js.Value, args []js.Value) any {
	h.pending = false
	h.resize()
	if len(args) > 0 {
		h.advanceMomentum(args[0].Float())
	}
	h.opts.Paint(h.ctx)
	h.syncCursor()
	h.syncInputFocus(false)
	h.syncCaret()
	return nil
}

// resize 把画布尺寸对齐到当前的 CSS 尺寸与 devicePixelRatio。
//
// Geometry follows resize/viewport events. Only DPR is polled each frame because
// moving between monitors can change it without a resize event.
func (h *host) resize() {
	dpr := js.Global().Get("devicePixelRatio").Float()
	if dpr <= 0 {
		dpr = 1
	}
	if h.observeSize && !h.geometryDirty && h.ctx.DPI() == float32(96*dpr) {
		return
	}
	h.geometryDirty = false
	h.syncViewport()
	cssW := h.canvas.Get("clientWidth").Float()
	cssH := h.canvas.Get("clientHeight").Float()
	if cssW < 1 {
		cssW = float64(h.opts.Width)
	}
	if cssH < 1 {
		cssH = float64(h.opts.Height)
	}
	if cssW < 1 {
		cssW = 800
	}
	if cssH < 1 {
		cssH = 600
	}
	pw := int(cssW*dpr + 0.5)
	ph := int(cssH*dpr + 0.5)
	resized := false
	if h.canvas.Get("width").Int() != pw {
		h.canvas.Set("width", pw)
		resized = true
	}
	if h.canvas.Get("height").Int() != ph {
		h.canvas.Set("height", ph)
		resized = true
	}
	if resized || h.ctx.Width() != float32(cssW) || h.ctx.Height() != float32(cssH) || h.ctx.DPI() != float32(96*dpr) {
		h.ctx.resize(pw, ph, float32(cssW), float32(cssH), float32(96*dpr))
	}
}

func (h *host) windowSize() (int, int, bool) {
	w := h.canvas.Get("clientWidth").Float()
	ht := h.canvas.Get("clientHeight").Float()
	if w < 1 || ht < 1 {
		return 0, 0, false
	}
	return int(w + 0.5), int(ht + 0.5), true
}

// syncCaret 把隐藏 textarea 挪到光标下方，输入法候选窗才会贴着光标。
func (h *host) syncCaret() {
	if h.opts.Caret == nil {
		return
	}
	x, y, _, ch, ok := h.opts.Caret()
	if !ok {
		return
	}
	h.positionInput(x, y+ch)
}

// ===== 事件绑定 ========================================================

func (h *host) bind(doc js.Value) {
	win := js.Global()
	h.fnFrame = js.FuncOf(h.frame)
	h.fnSize = js.FuncOf(func(js.Value, []js.Value) any {
		h.geometryDirty = true
		h.stopMomentum()
		h.requestFrame()
		return nil
	})
	h.fnDown = js.FuncOf(h.onPointerDown)
	h.fnMove = js.FuncOf(h.onPointerMove)
	h.fnUp = js.FuncOf(h.onPointerUp)
	h.fnCancel = js.FuncOf(h.onPointerCancel)
	h.fnLeave = js.FuncOf(func(js.Value, []js.Value) any {
		// 拖拽中离开画布不算「移出」：Windows 在捕获状态下也照样继续上报客户区外的
		// 坐标，控件靠这个把拖到边界外的选区接住。
		if h.pointer.active {
			return nil
		}
		h.clearHover()
		return nil
	})
	h.fnWheel = js.FuncOf(h.onWheel)
	h.fnKeyDn = js.FuncOf(h.onKeyDown)
	h.fnKeyUp = js.FuncOf(h.onKeyUp)
	h.fnInput = js.FuncOf(h.onTextInput)
	h.fnBeforeInput = js.FuncOf(h.onBeforeInput)
	h.fnCompS = js.FuncOf(h.onCompositionStart)
	h.fnCompU = js.FuncOf(h.onCompositionUpdate)
	h.fnCompE = js.FuncOf(h.onCompositionEnd)
	h.fnPaste = js.FuncOf(h.onPaste)
	h.fnCopy = js.FuncOf(h.onCopyCut)
	h.fnCtx = js.FuncOf(h.onContextMenu)
	h.fnBlur = js.FuncOf(func(js.Value, []js.Value) any {
		h.cancelPointer()
		if h.opts.FrameUpdate != nil {
			h.opts.FrameUpdate(false, false, 0, 0)
		}
		h.requestFrame()
		return nil
	})
	h.fnFocus = js.FuncOf(func(js.Value, []js.Value) any {
		if h.opts.FrameUpdate != nil {
			h.opts.FrameUpdate(false, true, 0, 0)
		}
		h.requestFrame()
		return nil
	})
	h.fnVisibility = js.FuncOf(func(js.Value, []js.Value) any {
		if doc.Get("hidden").Bool() {
			h.cancelPointer()
		}
		return nil
	})
	h.fnFonts = js.FuncOf(func(js.Value, []js.Value) any {
		// 自定义字体（webfont）加载完成前量出来的宽度是回退字体的宽度，字体一到
		// 就把度量缓存丢掉重算，否则整屏文字会按错的宽度排版。
		h.ctx.clearFontCache()
		h.requestFrame()
		return nil
	})

	h.listen(h.canvas, "pointerdown", h.fnDown, false)
	h.listen(h.canvas, "pointerleave", h.fnLeave, false)
	// move / up 挂 window 而不是 canvas：拖到画布外面（选一段文字、拖滚动条）
	// 时事件还得继续来。挂 canvas 就得用 setPointerCapture，而那个调用在
	// pointerId 失效时会抛异常，抛进 wasm 就是整个程序挂掉。
	h.listen(win, "pointermove", h.fnMove, true)
	h.listen(win, "pointerup", h.fnUp, true)
	h.listen(win, "pointercancel", h.fnCancel, true)
	h.listen(h.canvas, "lostpointercapture", h.fnCancel, true)
	h.listen(h.canvas, "wheel", h.fnWheel, false)
	h.listen(h.canvas, "contextmenu", h.fnCtx, false)
	// 键盘挂 window：焦点在隐藏 textarea 上时事件冒泡到这里，焦点万一丢了
	// （用户点了别处、浏览器吞了一次 focus）也还能接住。
	h.listen(win, "keydown", h.fnKeyDn, false)
	h.listen(win, "keyup", h.fnKeyUp, true)
	h.listen(h.textarea, "beforeinput", h.fnBeforeInput, false)
	h.listen(h.textarea, "input", h.fnInput, false)
	h.listen(h.textarea, "compositionstart", h.fnCompS, false)
	h.listen(h.textarea, "compositionupdate", h.fnCompU, true)
	h.listen(h.textarea, "compositionend", h.fnCompE, false)
	h.listen(win, "paste", h.fnPaste, false)
	h.listen(win, "copy", h.fnCopy, false)
	h.listen(win, "cut", h.fnCopy, false)
	h.listen(win, "blur", h.fnBlur, true)
	h.listen(win, "focus", h.fnFocus, true)
	h.listen(doc, "visibilitychange", h.fnVisibility, true)

	// ResizeObserver also covers changes to an embedded canvas's CSS container.
	if ro := js.Global().Get("ResizeObserver"); ro.Truthy() {
		ro.New(h.fnSize).Call("observe", h.canvas)
		h.observeSize = true
	}
	h.listen(win, "resize", h.fnSize, true)
	h.listen(win, "orientationchange", h.fnSize, true)
	if viewport := win.Get("visualViewport"); viewport.Truthy() {
		h.listen(viewport, "resize", h.fnSize, true)
		h.listen(viewport, "scroll", h.fnSize, true)
	}
	if fonts := doc.Get("fonts"); fonts.Truthy() {
		h.listen(fonts, "loadingdone", h.fnFonts, true)
		if ready := fonts.Get("ready"); ready.Truthy() {
			ready.Call("then", h.fnFonts)
		}
	}
}

// listen 统一带 options 注册：passive:false 才允许 preventDefault
// （wheel 在 Chrome 里默认是 passive，不显式关掉 preventDefault 会被忽略）。
func (h *host) listen(target js.Value, name string, fn js.Func, passive bool) {
	opts := js.Global().Get("Object").New()
	opts.Set("passive", passive)
	target.Call("addEventListener", name, fn, opts)
}

// foreignEditable 报告事件目标是不是「别人的」输入控件：页面外壳里若有搜索框
// 之类的真 DOM 输入，不该被我们抢走键盘。
//
// target 不一定是元素（键盘事件派发到 window 时 target 就是 window，刚加载完
// 可能是 document / body），它们没有 tagName / isContentEditable，而 syscall/js
// 对 undefined 调 Bool() 会 panic——一次 panic 整个 wasm 实例就退出，所以每个
// 属性都要先判类型。（probe.go 的宿主自检第一次跑就撞上了。）
func (h *host) foreignEditable(e js.Value) bool {
	t := e.Get("target")
	if !t.Truthy() || t.Type() != js.TypeObject || !h.textarea.Truthy() || t.Equal(h.textarea) {
		return false
	}
	if tag := t.Get("tagName"); tag.Type() == js.TypeString {
		switch strings.ToUpper(tag.String()) {
		case "INPUT", "TEXTAREA", "SELECT":
			return true
		}
	}
	if v := t.Get("isContentEditable"); v.Type() == js.TypeBoolean {
		return v.Bool()
	}
	return false
}
