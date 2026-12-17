package ui

import (
	"errors"

	"github.com/goedui/goed/ui/app"
	"github.com/goedui/goed/ui/components"
	"github.com/goedui/goed/ui/platform"
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

// 应用层只从 github.com/goedui/goed/ui 拿声明式 API。形状对齐 Vue 3 的 h(type, props?, children)：
//
//	var Hello = ui.Component(func(_ *ui.SetupContext) func() *ui.VNode {
//	    count := ui.Ref(0)
//	    return func() *ui.VNode {
//	        return ui.VStack(
//	            ui.Text("点击了 ", count, " 次"),
//	            ui.Button(ui.Props{OnClick: func() { count.Set(count.Get() + 1) }}, "点我"),
//	        )
//	    }
//	})

type (
	VNode              = runtime.VNode
	ComponentDef       = runtime.ComponentDef
	SetupContext       = runtime.SetupContext
	Props              = runtime.Props
	Style              = runtime.Style
	Color              = runtime.Color
	Theme              = theme.Theme
	App                = app.App
	KeyEvent           = runtime.KeyEvent
	KeyEventHandler    = runtime.KeyHandler
	CompositionHandler = runtime.CompositionHandler
	TextInputHandler   = runtime.TextInputHandler
	Dispatcher         = runtime.Dispatcher
	Menu               = components.Menu
	MenuItem           = components.MenuItem
	MenuRow            = components.MenuRow
	TextRun            = components.TextRun
	TextHighlight      = runtime.TextHighlight
	PaintContext       = renderer.Context
	PaintColor         = renderer.Color
	PaintTextStyle     = renderer.TextStyle
	Tab                = components.Tab
	RadioOption        = components.RadioOption
	// 视觉效果参数（挂在 Props 上，A==0 / nil 表示不启用）。
	GradientFill = runtime.GradientFill
	ShadowStyle  = runtime.ShadowStyle
	// QRLevel 是二维码纠错等级，值本身也可直接 String() 成 "L"/"M"/"Q"/"H"。
	QRLevel = components.Level
)

const (
	Start        = runtime.Start
	Center       = runtime.Center
	End          = runtime.End
	Stretch      = runtime.Stretch
	SpaceBetween = runtime.SpaceBetween

	QRLevelL = components.LevelL
	QRLevelM = components.LevelM
	QRLevelQ = components.LevelQ
	QRLevelH = components.LevelH

	OverflowVisible = runtime.OverflowVisible
	OverflowHidden  = runtime.OverflowHidden
	OverflowAuto    = runtime.OverflowAuto
	OverflowScroll  = runtime.OverflowScroll

	PositionRelative = runtime.PositionRelative
	PositionAbsolute = runtime.PositionAbsolute
	PositionSticky   = runtime.PositionSticky

	InsetTop    = runtime.InsetTop
	InsetRight  = runtime.InsetRight
	InsetBottom = runtime.InsetBottom
	InsetLeft   = runtime.InsetLeft
	InsetAll    = runtime.InsetAll

	KeySpace     = runtime.KeySpace
	KeyEnter     = runtime.KeyEnter
	KeyEscape    = runtime.KeyEscape
	KeyBackspace = runtime.KeyBackspace
	KeyTab       = runtime.KeyTab
	KeyHome      = runtime.KeyHome
	KeyEnd       = runtime.KeyEnd
	KeyLeft      = runtime.KeyLeft
	KeyUp        = runtime.KeyUp
	KeyRight     = runtime.KeyRight
	KeyDown      = runtime.KeyDown
	KeyPageUp    = runtime.KeyPageUp
	KeyPageDown  = runtime.KeyPageDown
	KeyDelete    = runtime.KeyDelete
	KeyA         = runtime.KeyA
	KeyC         = runtime.KeyC
	KeyF         = runtime.KeyF
	KeyH         = runtime.KeyH
	KeyJ         = runtime.KeyJ
	KeyL         = runtime.KeyL
	KeyN         = runtime.KeyN
	KeyO         = runtime.KeyO
	KeyP         = runtime.KeyP
	KeyR         = runtime.KeyR
	KeyS         = runtime.KeyS
	KeyT         = runtime.KeyT
	KeyV         = runtime.KeyV
	KeyW         = runtime.KeyW
	KeyX         = runtime.KeyX
	KeyY         = runtime.KeyY
	KeyZ         = runtime.KeyZ
	KeyF1        = runtime.KeyF1
	KeyF2        = runtime.KeyF2
	KeyF3        = runtime.KeyF3
	KeyF11       = runtime.KeyF11
)

func RGB(r, g, b uint8) Color     { return runtime.RGB(r, g, b) }
func RGBA(r, g, b, a uint8) Color { return runtime.RGBA(r, g, b, a) }

func Component(setup func(ctx *SetupContext) func() *VNode) *ComponentDef {
	return runtime.Component(setup)
}

func Ref[T any](v T) *runtime.Ref[T] {
	return runtime.NewRef(v)
}

func H(typ any, rest ...any) *VNode {
	return runtime.H(typ, rest...)
}

func Text(parts ...any) *VNode {
	return runtime.Text(parts...)
}

func RichText(p Props, runs ...TextRun) *VNode {
	return components.RichText(p, runs...)
}

func Markdown(p Props, source string) *VNode {
	return components.Markdown(p, source)
}

func VStack(parts ...any) *VNode {
	return components.VStack(parts...)
}

func HStack(parts ...any) *VNode {
	return components.HStack(parts...)
}

func Table(parts ...any) *VNode {
	return components.Table(parts...)
}

// Wrap 横向流式排列，一行放不下自动换行（CSS flex-wrap: wrap）。
func Wrap(parts ...any) *VNode {
	return components.Wrap(parts...)
}

func Button(first any, rest ...any) *VNode {
	return components.Button(first, rest...)
}

func Input(parts ...any) *VNode {
	return components.Input(parts...)
}

func Image(parts ...any) *VNode {
	return components.Image(parts...)
}

// QRCode 把文本（通常是链接）画成二维码。Props.Badge 在中央画品牌标签，
// Attrs["level"] 传 "L"/"M"/"Q"/"H" 或 ui.QRLevel*，Attrs["quiet"] 传静区模块数。
//
//	n := ui.QRCode(ui.Props{Style: ui.Style{Width: 220, Height: 220}}, "https://d.cn")
//	n.Attrs["level"] = ui.QRLevelH
func QRCode(parts ...any) *VNode {
	return components.QRCode(parts...)
}

// QRCodeWith 显式给出内容与纠错等级的二维码节点，其余样式走 Props。
func QRCodeWith(text string, level QRLevel, p Props) *VNode {
	return components.QRCodeWith(text, level, p)
}

// ParseQRLevel 解析 "L"/"M"/"Q"/"H"（大小写不敏感），未知值回退 M。
func ParseQRLevel(s string) QRLevel { return components.ParseLevel(s) }

// QRCodeInfo 返回编码后的版本与模块边长（用于显示「21×21」这类信息）。
func QRCodeInfo(text string, level QRLevel) (version, size int, err error) {
	return components.QRCodeInfo(text, level)
}

// QRCodePNG 把二维码编码成 PNG 字节。scale 是每模块像素（<=0 取 6），
// quiet 是静区模块数（传 -1 取 0，标准推荐 4）。内容过长时返回错误。
func QRCodePNG(text string, level QRLevel, scale, quiet int) ([]byte, error) {
	return components.QRCodePNG(text, level, scale, quiet)
}

func Textarea(parts ...any) *VNode {
	return components.Textarea(parts...)
}

// CodeEditor adds line numbers and syntax colors to the native text editor.
func CodeEditor(p Props, language string) *VNode { return components.CodeEditor(p, language) }

type CodeEditorOptions = components.CodeEditorOptions

func CodeEditorWith(p Props, options CodeEditorOptions) *VNode {
	return components.CodeEditorWith(p, options)
}

func Scroll(parts ...any) *VNode {
	return components.Scroll(parts...)
}

type VirtualListOptions = components.VirtualListOptions

type VariableListHeights = components.VariableListHeights

func VirtualList(p Props, options VirtualListOptions) *VNode {
	return components.VirtualList(p, options)
}

// HorizontalScrollbar renders a classic horizontal scrollbar for the overflow ID in Anchor.
func HorizontalScrollbar(p Props) *VNode { return components.HorizontalScrollbar(p) }

func ScrollOffset(id string) float32       { return components.ScrollOffset(id) }
func SetScrollOffset(id string, v float32) { components.SetScrollOffset(id, v) }
func ScrollMax(id string) float32          { return components.ScrollMax(id) }
func ScrollDragging() bool                 { return components.ScrollDragging() }
func ScrollBy(id string, delta float32)    { components.ScrollBy(id, delta) }

// ScrollToEnd 把滚动容器滚到最底。偏移会在下一次布局里被夹到合法范围，
// 所以内容不足一屏时等于不动。流式对话的「贴底」用它。
func ScrollToEnd(id string) { components.ScrollToEnd(id) }
func ScrollAxis(id string, delta float32, horizontal bool) {
	components.ScrollAxis(id, delta, horizontal)
}
func TextareaScrollY(id string) float32       { return components.TextareaScrollY(id) }
func TextareaScrollMax(id string) float32     { return components.TextareaScrollMax(id) }
func SetTextareaScrollY(id string, y float32) { components.SetTextareaScrollY(id, y) }
func PageTextarea(id string, dir float32)     { components.PageTextarea(id, dir) }
func TextareaOffsetY(id string, off int) float32 {
	return components.TextareaOffsetY(id, off)
}
func TextareaLineHeight(id string) float32 { return components.TextareaLineHeight(id) }
func FindByID(nodes []*VNode, id string) *VNode {
	return runtime.FindByID(nodes, id)
}
func LayoutRoot() []*VNode { return renderer.LayoutRoot() }

// PointerPosition returns the last pointer location in client DIP coordinates.
func PointerPosition() (x, y float32) { return renderer.PointerPos() }

// TextOffsetAt returns the source byte offset under a client DIP point without moving the caret.
func TextOffsetAt(n *VNode, x, y float32) (int, bool) {
	return components.TextOffsetAt(n, x, y)
}

func Switch(parts ...any) *VNode {
	return components.Switch(parts...)
}

// Slider creates a numeric range; OnChange is func(float64).
func Slider(p Props, min, max, step float64) *VNode {
	return components.Slider(p, min, max, step)
}

func Checkbox(parts ...any) *VNode {
	return components.Checkbox(parts...)
}

// RadioGroup presents a single choice as a horizontal segmented control.
func RadioGroup(parts ...any) *VNode { return components.RadioGroup(parts...) }

func Empty(parts ...any) *VNode {
	return components.Empty(parts...)
}

func Box(parts ...any) *VNode {
	return components.Box(parts...)
}

func Canvas(parts ...any) *VNode {
	return components.Canvas(parts...)
}

// Glyph 单个矢量图标节点（Icon 名字 + 可选 Size/Color），用于字段标签、行内装饰。
func Glyph(parts ...any) *VNode { return components.Glyph(parts...) }

// RegisterGlyph 登记应用自定义图标（同名覆盖引擎内置）。
func RegisterGlyph(name string, g components.GlyphPaint) { components.RegisterGlyph(name, g) }

// HasGlyph 报告图标名是否可用。
func HasGlyph(name string) bool { return components.HasGlyph(name) }

// PaintGlyphNamed 按名字把图标画进 (x,y,size) 的方框，返回是否真画了。
// Canvas 自绘里要复用同一套图标时用它，避免每个应用各抄一份几何。
func PaintGlyphNamed(ctx renderer.Context, name string, x, y, size float32, fg renderer.Color) bool {
	return components.PaintGlyph(ctx, name, x, y, size, fg)
}

func Divider(parts ...any) *VNode {
	return components.Divider(parts...)
}

func Select(parts ...any) *VNode {
	return components.Select(parts...)
}

func MenuBar(parts ...any) *VNode {
	return components.MenuBar(parts...)
}

// WindowCaption 是窗口右上角的最小化 / 最大化 / 关闭。
// 只负责绘制，点击由宿主的命中区处理。浏览器上返回 nil。
// 图形钉在客户区最右三格，不跟父级内边距走。
// Style.Width / Height optionally resize the strip and its native hit areas.
func WindowCaption(options ...Props) *VNode {
	return components.WindowCaption(options...)
}

func Tabs(parts ...any) *VNode {
	return components.Tabs(parts...)
}

// Tag 状态胶囊：圆角底 + 居中短文本。fg/bg 是 runtime.Color。
func Tag(parts ...any) *VNode {
	return components.Tag(parts...)
}

func SetSelectOpen(id string, open bool) {
	components.SetSelectOpen(id, open)
}

// ===== 文本编辑 ========================================================
// Input / Textarea 共用一套编辑核心。下面这些入口供应用层做「状态栏行列」、
// 「查找后选中并定位」、「弹出菜单里的剪切 / 复制 / 粘贴 / 撤销」等操作。

// SetFocus 设置焦点控件 id（"" 表示取消）。编辑器用它把焦点交给编辑区。
func SetFocus(id string) { runtime.SetFocus(id) }

// FocusedID 返回当前焦点控件 id。
func FocusedID() string { return runtime.FocusedID() }

func CaretLineCol(n *VNode) (line, col int) { return components.CaretLineCol(n) }

func FocusedCaretRect() (x, y, w, h float32, ok bool) { return components.FocusedCaretRect() }

func MoveCaret(n *VNode, line, col int) { components.MoveCaret(n, line, col) }

// MoveCaretAt places the caret at the closest glyph to a point inside an editor.
func MoveCaretAt(n *VNode, x, y float32) { components.MoveCaretAt(n, x, y) }

func SelectedRange(n *VNode) (from, to int, has bool) { return components.SelectedRange(n) }

func SelectRange(n *VNode, from, to int) { components.SelectRange(n, from, to) }

// ReplaceRange replaces a UTF-8 byte range as one undoable edit, preserving focus.
func ReplaceRange(n *VNode, from, to int, text string) bool {
	return components.ReplaceRange(n, from, to, text)
}

func SelectAll(n *VNode) { components.SelectAll(n) }

// SelectAllStay 全选，但不滚动视口。
func SelectAllStay(n *VNode) { components.SelectAllStay(n) }

// EditOp 执行标准编辑命令：undo / redo / cut / copy / paste / delete / selectall。
func EditOp(n *VNode, op string) bool { return components.EditOp(n, op) }

// EditOpID 按编辑框 id 执行同一套命令。
func EditOpID(id, op string) bool { return components.EditOpID(id, op) }

// ResetInputState 丢弃某个编辑框的内部状态（切换文件、重建界面时可用）。
func ResetInputState(id string) { components.ResetInputState(id) }

func Popover(parts ...any) *VNode {
	return components.Popover(parts...)
}

// Tooltip 锚在 Anchor 上方的单行提示，浮在内容之上，不被锚点盒子裁掉。
func Tooltip(parts ...any) *VNode {
	return components.Tooltip(parts...)
}

func Dialog(parts ...any) *VNode {
	return components.Dialog(parts...)
}

// Drawer shows a modal panel along the left edge, using Dialog's close behavior.
func Drawer(parts ...any) *VNode { return components.Drawer(parts...) }

// ContextMenu 右键面板：铺满父级的无色遮罩 + 一张按 atX/atY 摆的菜单卡片。
// 挂在节点（或它的祖先）的 OnContextMenu 回调里，用指针坐标构造它即可。
func ContextMenu(parts ...any) *VNode {
	return components.ContextMenu(parts...)
}

// ItemMenu 富内容下拉面板：图标 + 名称 + 一行说明，当前项高亮。
// 它贴 Anchor 摆，装不下时自动翻到上方，适合长在输入区上方的模式切换。
func ItemMenu(parts ...any) *VNode {
	return components.ItemMenu(parts...)
}

func NewDispatcher(post func(func())) *Dispatcher {
	return runtime.NewDispatcher(post)
}

// NewUIDispatcher 创建投递到 UI 线程的调度器。
//
// post 每次投递时才解析，而不是构造时捕获：宿主要在 Run 里才绑定
// platform.Post，而应用状态通常在 Run 之前就建好了。构造时拷一份
// platform.Post 只会拿到 nil，于是投递永远只入队、没人执行 —— 界面
// 收不到后台消息。
func NewUIDispatcher() *Dispatcher {
	return runtime.NewLazyDispatcher(func() func(func()) { return platform.Post })
}

func CreateApp(root *ComponentDef) *App {
	return app.CreateApp(root)
}

// OpenPath opens a file or folder with the operating system's associated application.
func OpenPath(path string) error {
	if platform.OpenPath == nil {
		return errors.New("当前平台不支持打开关联程序")
	}
	return platform.OpenPath(path)
}

func OpenFile(title, filter string) (string, bool, error) {
	if platform.OpenFile == nil {
		return "", false, errors.New("当前平台不支持选择文件")
	}
	return platform.OpenFile(title, filter)
}

func OpenFolder(title string) (string, bool, error) {
	if platform.OpenFolder == nil {
		return "", false, errors.New("folder selection is unavailable")
	}
	return platform.OpenFolder(title)
}

func SaveFile(title, name, filter, ext string) (string, bool, error) {
	if platform.SaveFile == nil {
		return "", false, errors.New("当前平台不支持选择文件")
	}
	return platform.SaveFile(title, name, filter, ext)
}

// DoDragDropFiles 把一组磁盘路径交给系统拖放（Windows 上是 OLE DoDragDrop）。
//
// 阻塞到用户松手或取消，必须在 UI 线程调用。paths 必须位于同一父目录；
// 未实现的平台返回错误。
func DoDragDropFiles(paths []string) error {
	if platform.DoDragDropFiles == nil {
		return errors.New("当前平台不支持拖出文件")
	}
	return platform.DoDragDropFiles(paths)
}

// SetAfterPaint 注册每帧绘制完成后的回调（此时布局已生效）。
// 应用层用它做「打开文件后定位光标」这类依赖布局坐标的收尾动作。
func SetAfterPaint(fn func()) {
	if fn == nil {
		app.SetAfterPaint(nil)
		return
	}
	app.SetAfterPaint(func(renderer.Context) { fn() })
}

// SetWindowSize 在运行期把窗口客户区改成 w x h（逻辑 DIP）。
// 窗口就绪前调用返回 false。应用层用它做响应式布局。
func SetWindowSize(w, h int) bool {
	if platform.SetWindowSize == nil {
		return false
	}
	return platform.SetWindowSize(w, h)
}

// WindowSize 返回当前客户区逻辑尺寸（DIP）。窗口就绪前 ok 为 false。
func WindowSize() (w, h int, ok bool) {
	if platform.GetWindowSize == nil {
		return 0, 0, false
	}
	return platform.GetWindowSize()
}

// ToggleMaximize 切换窗口最大化 / 还原。窗口就绪前返回 false。
func ClipboardSet(text string) {
	if platform.ClipboardSet != nil {
		platform.ClipboardSet(text)
	}
}

func ClipboardGet() string {
	if platform.ClipboardGet == nil {
		return ""
	}
	return platform.ClipboardGet()
}

// ClipboardImage returns the image on the system clipboard as PNG bytes.
func ClipboardImage() ([]byte, bool) {
	if platform.ClipboardImage == nil {
		return nil, false
	}
	return platform.ClipboardImage()
}

func ToggleMaximize() bool {
	if platform.ToggleMaximize == nil {
		return false
	}
	return platform.ToggleMaximize()
}

// CloseWindow 关闭窗口，与标题栏关闭按钮同一条路。窗口就绪前无效果。
func CloseWindow() {
	if platform.CloseWindow != nil {
		platform.CloseWindow()
	}
}

// SetTitle 同时更新标题栏显示与窗口标题。编辑器打开 / 另存为后调用，
// 标题里的文件名才会跟着走。
func SetTitle(title string) { platform.SetTitle(title) }

// Frame 返回当前窗口装饰状态（标题、是否最大化、系统按钮悬停）。
// 自绘标题栏的应用每帧读它来画最小化 / 最大化 / 关闭。
func Frame() platform.FrameState { return platform.Frame() }

// CaptionButton 标识自定义标题栏右侧的系统按钮。
type CaptionButton = platform.CaptionButton

const (
	CaptionNone  = platform.CaptionNone
	CaptionMin   = platform.CaptionMin
	CaptionMax   = platform.CaptionMax
	CaptionClose = platform.CaptionClose
)

// CaptionButtons 报告宿主有没有系统标题栏按钮。浏览器里为 false，
// 自绘标题栏时不要再画那三个死按钮。
func CaptionButtons() bool { return platform.CaptionButtons }

// TitleBarHeight / CaptionButtonWidth 是自绘标题栏必须对齐的命中区（DIP）。
// 关闭在宽 - CaptionButtonWidth，最大化再往左一格，最小化再往左一格。
const (
	TitleBarHeight     = renderer.TitleBarHeight
	CaptionButtonWidth = renderer.CaptionButtonWidth
)

// SetCloseGuard 注册关闭前的询问。返回 false 时窗口留着（未保存的修改）。
// 传 nil 表示直接关。标题栏关闭、菜单退出、系统关闭都走这里。
func SetCloseGuard(fn func() bool) { app.SetCloseGuard(fn) }

// RegisterTheme 登记自定义主题，之后可用 CreateApp(...).Theme("name")。
func RegisterTheme(t Theme) { theme.Register(t) }

// LookupTheme 按名称取主题，未知名称回退到默认。
func LookupTheme(name string) Theme { return theme.Lookup(name) }

// SetTheme 运行中切换当前应用主题。
func SetTheme(t Theme) { app.SetTheme(t) }

// CurrentTheme 返回当前应用主题。
func CurrentTheme() Theme { return app.CurrentTheme() }
