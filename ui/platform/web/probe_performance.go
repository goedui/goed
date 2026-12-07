//go:build js && wasm && webprobe

package web

import (
	"fmt"
	"strings"
	"syscall/js"

	"github.com/goedui/goed/ui/renderer"
)

func runPerformanceChecks() {
	canvas := js.Global().Get("document").Call("createElement", "canvas")
	canvas.Set("width", 300)
	canvas.Set("height", 200)
	ctx := canvas.Call("getContext", "2d")
	c := newCanvasContext(canvas, ctx)
	c.resize(300, 200, 300, 200, 96)
	st := renderer.TextStyle{FontFamily: "Arial", FontSize: 14, Color: renderer.RGB(0, 0, 0)}
	f := c.fontFor(st)
	near := st
	near.FontSize = 14.00001
	probeCheck("Equivalent fonts reuse metrics", c.fontFor(near) == f, "half-DIP normalization")

	want := "A你🙂\nB\n"
	m := c.textLayout(want, 35, f)
	c.DrawText(want, 0, 0, 35, 200, st)
	probeCheck("Paint reuses wrapped text", c.textLayout(want, 35, f) == m && strings.Join(m.wrapped, "") == "A你🙂B", fmt.Sprint(m.wrapped))
	lay := c.LayoutText("A你🙂", 200, st)
	last := lay.Points[len(lay.Points)-1]
	probeCheck("UTF-8 caret offsets", last.Off == len("A你🙂") && last.X == c.measureLine("A你🙂", f), fmt.Sprint(last))

	red, blue := renderer.RGB(255, 0, 0), renderer.RGB(0, 0, 255)
	c.Clear(renderer.RGB(255, 255, 255))
	c.fillColor(red)
	c.selectFont(f)
	c.PushClip(0, 0, 100, 100)
	c.FillRect(0, 0, 20, 20, blue)
	c.selectFont(c.fontFor(renderer.TextStyle{FontSize: 25}))
	c.PopClip()
	c.FillRect(30, 0, 20, 20, red)
	pix := ctx.Call("getImageData", 35, 5, 1, 1).Get("data")
	probeCheck("Canvas state survives clip restore", pix.Index(0).Int() == 255 && pix.Index(2).Int() == 0 && c.lastFont == f.css && ctx.Get("font").String() != "10px sans-serif", "fill and font restored together")

	for i := 0; i < 5200; i++ {
		c.textLayout(fmt.Sprintf("%d%s", i, strings.Repeat("中", 280)), 20, f)
	}
	valid := len(c.textMeasures.entries) <= textMeasureCap && c.textMeasures.bytes <= maxTextCacheBytes
	for k, v := range c.textMeasures.entries {
		valid = valid && strings.Join(v.wrapped, "") == k.text
	}
	probeCheck("Text cache byte budget and FIFO", valid, fmt.Sprintf("entries=%d bytes=%d", len(c.textMeasures.entries), c.textMeasures.bytes))
	c.clearFontCache()
	probeCheck("Font invalidation clears layouts", len(c.fonts) == 0 && len(c.textMeasures.entries) == 0, "font reload")
	for i := 0; i < maxCachedFonts+10; i++ {
		c.fontFor(renderer.TextStyle{FontSize: float32(i + 10)})
	}
	probeCheck("Font count stays bounded", len(c.fonts) <= maxCachedFonts, fmt.Sprint(len(c.fonts)))

	c.DrawPixels([]byte{255, 0, 0, 255}, 1, 1, 0, 0, 1, 1)
	old := c.pix.canvas
	c.DrawPixels(make([]byte, 16), 2, 2, 0, 0, 2, 2)
	probeCheck("Pixel resize frees old backing", old.Get("width").Int() == 0 && old.Get("height").Int() == 0, "offscreen canvas released")
	probeCheck("Image dimensions bounded before allocation", !validImageSize(1<<30, 1<<30) && !validImageSize(0, 100), "overflow-safe size checks")
}
