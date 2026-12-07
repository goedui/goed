//go:build js && wasm

// Package web 是 goed/ui 在浏览器里的宿主：Canvas 2D 渲染后端 + DOM 事件宿主。
// 应用代码只依赖 ui/platform 契约，本包是实现侧。
//
// 对外坐标一律 DIP，进 canvas 之前乘一次 devicePixelRatio（见 resize 里的
// setTransform）；文本折行必须自己算（见 wrapLines）——Canvas 只提供逐串度量。
//
// 选 Canvas 2D 而不是 WebGL / WebGPU：引擎的绘制模型就是一堆即时的 FillRect /
// DrawText / DrawImage（没有顶点也没有着色器），而文本要走浏览器自己的字体栈
// （subpixel 定位、CJK 回退、emoji 彩色字体），自己上 WebGL 得内嵌字体做 shaping。
package web

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strconv"
	"strings"
	"syscall/js"

	"github.com/goedui/goed/ui/renderer"
)

// 解码后的图片缓存上限。缓存的意义：DrawImage 的 data 是「同一张图的字节」，
// 每帧都会原样传进来，不解码缓存就是每帧重解码一张几 MB 的 PNG。
const (
	maxCachedImages     = 24
	maxCachedImageBytes = 64 << 20
	// maxImagePixels 挡住超大图：解码成 NRGBA 是 4 字节/像素，
	// 一张 1 亿像素的图会直接吃掉 400MB。
	maxImagePixels = 32 << 20
)

// canvasContext 把 Canvas 2D 接到 renderer.Context。
type canvasContext struct {
	canvas js.Value // <canvas> 元素
	ctx    js.Value // CanvasRenderingContext2D

	// scale 是「设备像素 / DIP」，等于 devicePixelRatio。
	scale  float32
	dpi    float32
	width  float32
	height float32
	pixelW int
	pixelH int

	// clips 记录 PushClip 的深度。canvas 的裁剪栈是 save/restore，Clear 时必须先把
	// 残留的裁剪弹干净，否则整屏清不干净（组件漏掉 PopClip 时能看出来）。
	clips int

	// lastFont 避免每帧重复写 ctx.font：一次属性写就要重新解析字体串。
	lastFont     string
	fonts        map[fontKey]*fontMetrics
	textMeasures textMeasureCache
	state        canvasState
	states       []canvasState
	colors       map[renderer.Color]string

	images     map[uint64]*cachedImage
	imageOrder []uint64
	imageBytes int

	pix *pixelSurface
}

// cachedImage 是一张解码好、放在离屏 canvas 上的图片。
//
// 为什么不用 createImageBitmap：它是异步的（返回 Promise），而
// renderer.Context.DrawImage 是同步调用——异步解码意味着「本帧画不出来，
// 解码完再请求一帧」，调用方每次都要接受一次闪烁。Go 的 image/png、image/jpeg、
// image/gif 都是纯 Go 实现，wasm 下照常工作，同步解码 + putImageData 到离屏
// canvas 之后，drawImage 就能同步拿到缩放结果。
type cachedImage struct {
	canvas js.Value
	w, h   int
	bytes  int
}

// pixelSurface 是 DrawPixels 用的复用缓冲。每帧都新建 Uint8ClampedArray +
// ImageData 会把 GC 压力堆到浏览器上，尺寸不变就复用同一份。
type pixelSurface struct {
	canvas js.Value
	octx   js.Value
	array  js.Value // Uint8ClampedArray
	data   js.Value // ImageData
	w, h   int
}

func newPixelSurface(pw, ph int) *pixelSurface {
	doc := js.Global().Get("document")
	c := doc.Call("createElement", "canvas")
	c.Set("width", pw)
	c.Set("height", ph)
	octx := c.Call("getContext", "2d")
	arr := js.Global().Get("Uint8ClampedArray").New(pw * ph * 4)
	data := js.Global().Get("ImageData").New(arr, pw, ph)
	return &pixelSurface{canvas: c, octx: octx, array: arr, data: data, w: pw, h: ph}
}

func newCanvasContext(canvas, ctx2d js.Value) *canvasContext {
	return &canvasContext{
		canvas: canvas,
		ctx:    ctx2d,
		scale:  1,
		dpi:    96,
		fonts:  map[fontKey]*fontMetrics{},
		images: map[uint64]*cachedImage{},
	}
}

// resize 把 canvas 的 backing store 对齐到 CSS 尺寸 × devicePixelRatio。
//
// width / height 是 CSS 像素（DIP），pixelW / pixelH 是 backing store 的像素数。
// 设置 canvas.width / canvas.height 会把 2D 上下文的**全部状态**（变换、样式、
// 裁剪栈）重置，所以这里必须重新 setTransform。
func (c *canvasContext) resize(pixelW, pixelH int, width, height, dpi float32) {
	if pixelW < 1 {
		pixelW = 1
	}
	if pixelH < 1 {
		pixelH = 1
	}
	if dpi <= 0 {
		dpi = 96
	}
	c.pixelW, c.pixelH = pixelW, pixelH
	c.width, c.height = width, height
	c.dpi = dpi
	c.scale = dpi / 96
	if c.scale <= 0 {
		c.scale = 1
	}
	c.clips = 0
	c.lastFont = ""
	c.state = canvasState{}
	clear(c.states)
	c.states = c.states[:0]
	// setTransform 之外还要把上一次的变换基线钉住：save/restore 栈里的
	// 内容已经随 canvas.width 赋值清空了，这里写的就是新基线。
	c.ctx.Call("setTransform", c.scale, 0, 0, c.scale, 0, 0)
	c.ctx.Set("textBaseline", "alphabetic")
	c.ctx.Set("textAlign", "left")
	c.ctx.Set("fontKerning", "none")
	c.ctx.Set("letterSpacing", "0px")
	c.ctx.Set("lineJoin", "miter")
	c.ctx.Set("lineCap", "butt")
	c.ctx.Set("imageSmoothingQuality", "high")
}

func (c *canvasContext) Width() float32  { return c.width }
func (c *canvasContext) Height() float32 { return c.height }
func (c *canvasContext) DPI() float32    { return c.dpi }

func (c *canvasContext) Clear(col renderer.Color) {
	// 先把残留的裁剪弹干净：canvas 的裁剪是栈式的，只要有一层没收，
	// 下面这次全屏 fillRect 就只覆盖那一小块。
	for c.clips > 0 {
		c.restoreState()
		c.clips--
	}
	c.ctx.Call("setTransform", 1, 0, 0, 1, 0, 0)
	c.fillColor(col)
	c.ctx.Call("fillRect", 0, 0, c.pixelW, c.pixelH)
	c.ctx.Call("setTransform", c.scale, 0, 0, c.scale, 0, 0)
}

// RotateAt 绕 (cx, cy) 旋转后续绘制（顺时针，y 向下），实现
// renderer.TransformPainter。canvas 的基准变换是 DPI 缩放（见 resize），这里在
// 它之上叠一个「DIP 空间里的旋转」：先转再缩放。canvas 的 setTransform(a,b,c,d,e,f)
// 与 D2D 的行向量矩阵一一对应（a=m11、b=m12、c=m21、d=m22、e=m31、f=m32），
// 所以两端的旋转方向天然一致。
func (c *canvasContext) RotateAt(deg, cx, cy float32) {
	if deg == 0 {
		return
	}
	s := float64(c.scale)
	sn, co := math.Sincos(float64(deg) * math.Pi / 180)
	dx := float64(cx)*(1-co) + float64(cy)*sn
	dy := float64(cy)*(1-co) - float64(cx)*sn
	c.ctx.Call("setTransform", s*co, s*sn, -s*sn, s*co, s*dx, s*dy)
}

// ResetTransform 回到 DPI 缩放基线（不是恒等矩阵 —— 那会把 DPI 缩放一并丢掉）。
func (c *canvasContext) ResetTransform() {
	c.ctx.Call("setTransform", c.scale, 0, 0, c.scale, 0, 0)
}

func (c *canvasContext) FillRect(x, y, w, h float32, col renderer.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	c.fillColor(col)
	c.ctx.Call("fillRect", x, y, w, h)
}

func (c *canvasContext) FillRoundedRect(x, y, w, h, r float32, col renderer.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	if r <= 0 {
		c.FillRect(x, y, w, h, col)
		return
	}
	// 半径超过一半时圆角矩形本身退化，与 linux 后端的钳法保持一致。
	if max := minf(w, h) / 2; r > max {
		r = max
	}
	if r <= 0 {
		c.FillRect(x, y, w, h, col)
		return
	}
	c.fillColor(col)
	roundRectPath(c.ctx, x, y, w, h, r)
	c.ctx.Call("fill")
}

// DrawRoundedRect 用同一条圆角路径描边。线骑在边上，直边和四角同粗。
// 不走点阵拼接：那条路四角会比直边深，圆角幅度也不匀。
func (c *canvasContext) DrawRoundedRect(x, y, w, h, r float32, col renderer.Color, width float32) {
	if w <= 0 || h <= 0 {
		return
	}
	if r <= 0 {
		c.DrawRect(x, y, w, h, col, width)
		return
	}
	if width <= 0 {
		width = 1
	}
	if max := minf(w, h) / 2; r > max {
		r = max
	}
	c.strokeColor(col, width)
	c.ctx.Set("lineJoin", "round")
	roundRectPath(c.ctx, x, y, w, h, r)
	c.ctx.Call("stroke")
}

// DrawRect 走 strokeRect：Direct2D 的 DrawRectangle 是**骑在路径上**描边
// （一半在矩形内、一半在外），canvas 的 stroke 也是同一套语义，两边对得上。
// linux 后端往内填四条边，本来就与 windows 不一致，这里以 windows 为准。
func (c *canvasContext) DrawRect(x, y, w, h float32, col renderer.Color, width float32) {
	if w <= 0 || h <= 0 {
		return
	}
	if width <= 0 {
		width = 1
	}
	c.strokeColor(col, width)
	c.ctx.Call("strokeRect", x, y, w, h)
}

func (c *canvasContext) DrawLine(x1, y1, x2, y2 float32, col renderer.Color, width float32) {
	if width <= 0 {
		width = 1
	}
	c.strokeColor(col, width)
	c.ctx.Call("beginPath")
	c.ctx.Call("moveTo", x1, y1)
	c.ctx.Call("lineTo", x2, y2)
	c.ctx.Call("stroke")
}

func (c *canvasContext) DrawImage(data []byte, x, y, w, h float32) {
	if w <= 0 || h <= 0 {
		return
	}
	img := c.imageFor(data)
	if img == nil {
		return
	}
	c.smoothImages(true)
	c.ctx.Call("drawImage", img.canvas, x, y, w, h)
}

// DrawImageRounded 画圆角图片，实现 renderer.ImagePainter。
//
// 直接用 canvas 的裁剪路径：建一个圆角矩形路径、clip 上去、再 drawImage。
//
// 为什么不是「离屏画布 + destination-in 遮罩」那套：实测两者画出来的像素
// 一模一样（圆角边缘都有完整的覆盖率过渡，见 ui/platform/web/probe.go 的
// 「DrawImageRounded 边缘抗锯齿」一项），而遮罩那套要多维护一份按尺寸缓存的
// 离屏画布——同一张图在不同尺寸下画几次就是几份全尺寸副本，内存不值这个价。
//
// 依赖 clip 的抗锯齿是这个后端的一个前提：Chrome / Edge / Firefox 现在都做，
// 但它是规范没写死的行为，所以 probe 里那条断言就是它的回归哨兵。
func (c *canvasContext) DrawImageRounded(data []byte, x, y, w, h, r float32) {
	if w <= 0 || h <= 0 {
		return
	}
	if r <= 0 || r*2 > w || r*2 > h {
		c.DrawImage(data, x, y, w, h)
		return
	}
	img := c.imageFor(data)
	if img == nil {
		return
	}
	c.saveState()
	roundRectPath(c.ctx, x, y, w, h, r)
	c.ctx.Call("clip")
	c.smoothImages(true)
	c.ctx.Call("drawImage", img.canvas, x, y, w, h)
	c.restoreState()
}

// DrawPixels 把一块 NRGBA 近邻缩放着画上去。
//
// 近邻而不是线性：接口注释里写明这块缓冲是「游戏画面、实时可视化」用的，
// 放大时要看得见像素格。DrawImage 那条路则相反，保持线性 + high。
func (c *canvasContext) DrawPixels(pix []byte, pw, ph int, x, y, w, h float32) {
	if !validImageSize(pw, ph) || w <= 0 || h <= 0 {
		return
	}
	need := pw * ph * 4
	if len(pix) < need {
		return
	}
	if c.pix == nil || c.pix.w != pw || c.pix.h != ph {
		if c.pix != nil {
			releaseCanvas(c.pix.canvas)
		}
		c.pix = newPixelSurface(pw, ph)
	}
	js.CopyBytesToJS(c.pix.array, pix[:need])
	c.pix.octx.Call("putImageData", c.pix.data, 0, 0)
	c.smoothImages(false)
	c.ctx.Call("drawImage", c.pix.canvas, x, y, w, h)
}

func (c *canvasContext) PushClip(x, y, w, h float32) {
	// Keep the state mirror paired with Canvas save/restore.
	c.saveState()
	c.ctx.Call("beginPath")
	if w <= 0 || h <= 0 {
		c.ctx.Call("rect", x, y, 0, 0)
	} else {
		c.ctx.Call("rect", x, y, w, h)
	}
	c.ctx.Call("clip")
	c.clips++
}

func (c *canvasContext) PopClip() {
	if c.clips <= 0 {
		return
	}
	c.restoreState()
	c.clips--
}

// ===== 图片 ============================================================

func (c *canvasContext) imageFor(data []byte) *cachedImage {
	if len(data) == 0 {
		return nil
	}
	key := hashBytes(data)
	if img, ok := c.images[key]; ok {
		return img
	}
	img := decodeImage(data)
	if img == nil {
		return nil
	}
	c.remember(key, img)
	return img
}

func (c *canvasContext) remember(key uint64, img *cachedImage) {
	c.images[key] = img
	c.imageOrder = append(c.imageOrder, key)
	c.imageBytes += img.bytes
	for len(c.imageOrder) > maxCachedImages || (c.imageBytes > maxCachedImageBytes && len(c.imageOrder) > 1) {
		old := c.imageOrder[0]
		c.imageOrder = c.imageOrder[1:]
		if victim, ok := c.images[old]; ok {
			c.imageBytes -= victim.bytes
			releaseCanvas(victim.canvas)
			delete(c.images, old)
		}
	}
}

// decodeImage 同步解码并贴到离屏 canvas 上。任何一步失败都返回 nil
// （画不出来可以，画错不行）。
func decodeImage(data []byte) *cachedImage {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !validImageSize(config.Width, config.Height) {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if !validImageSize(w, h) {
		return nil
	}
	// 统一转成 NRGBA：ImageData 要的正是「非预乘 RGBA」，与 image.NRGBA
	// 的内存布局逐字节一致，可以直接 memcpy。
	rgba, ok := src.(*image.NRGBA)
	if !ok || rgba.Stride != w*4 || len(rgba.Pix) != w*h*4 {
		rgba = image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(rgba, rgba.Bounds(), src, b.Min, draw.Src)
	}

	doc := js.Global().Get("document")
	off := doc.Call("createElement", "canvas")
	off.Set("width", w)
	off.Set("height", h)
	octx := off.Call("getContext", "2d")
	arr := js.Global().Get("Uint8ClampedArray").New(len(rgba.Pix))
	js.CopyBytesToJS(arr, rgba.Pix)
	octx.Call("putImageData", js.Global().Get("ImageData").New(arr, w, h), 0, 0)
	return &cachedImage{canvas: off, w: w, h: h, bytes: len(rgba.Pix)}
}

func validImageSize(w, h int) bool {
	return w > 0 && h > 0 && w <= maxImagePixels/h
}

func releaseCanvas(canvas js.Value) {
	// Release the backing store immediately instead of waiting for browser GC.
	canvas.Set("width", 0)
	canvas.Set("height", 0)
}

func hashBytes(data []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(data)
	return h.Sum64()
}

// ===== 工具 ============================================================

// roundRectPath 用 arcTo 画圆角矩形路径。刻意不用 ctx.roundRect：
// 那个方法 Chrome 99 才有，arcTo 是初版 canvas 就有的。
func roundRectPath(ctx js.Value, x, y, w, h, r float32) {
	ctx.Call("beginPath")
	ctx.Call("moveTo", x+r, y)
	ctx.Call("lineTo", x+w-r, y)
	ctx.Call("arcTo", x+w, y, x+w, y+r, r)
	ctx.Call("lineTo", x+w, y+h-r)
	ctx.Call("arcTo", x+w, y+h, x+w-r, y+h, r)
	ctx.Call("lineTo", x+r, y+h)
	ctx.Call("arcTo", x, y+h, x, y+h-r, r)
	ctx.Call("lineTo", x, y+r)
	ctx.Call("arcTo", x, y, x+r, y, r)
	ctx.Call("closePath")
}

func cssColor(c renderer.Color) string {
	r := clamp8(c.R * 255)
	g := clamp8(c.G * 255)
	b := clamp8(c.B * 255)
	a := c.A
	if a < 0 {
		a = 0
	}
	if a > 1 {
		a = 1
	}
	var sb strings.Builder
	sb.Grow(24)
	if a >= 1 {
		sb.WriteString("rgb(")
		sb.WriteString(strconv.Itoa(int(r)))
		sb.WriteByte(',')
		sb.WriteString(strconv.Itoa(int(g)))
		sb.WriteByte(',')
		sb.WriteString(strconv.Itoa(int(b)))
		sb.WriteByte(')')
		return sb.String()
	}
	sb.WriteString("rgba(")
	sb.WriteString(strconv.Itoa(int(r)))
	sb.WriteByte(',')
	sb.WriteString(strconv.Itoa(int(g)))
	sb.WriteByte(',')
	sb.WriteString(strconv.Itoa(int(b)))
	sb.WriteByte(',')
	sb.WriteString(strconv.FormatFloat(float64(a), 'f', 3, 32))
	sb.WriteByte(')')
	return sb.String()
}

func clamp8(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func minf(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

// jsNumber 把 js.Value 读成数字。属性不存在时 Get 返回 undefined，
// 而 Value.Float() 对非 number 会 panic，所以必须先判类型。
func jsNumber(v js.Value) (float64, bool) {
	if v.Type() != js.TypeNumber {
		return 0, false
	}
	return v.Float(), true
}
