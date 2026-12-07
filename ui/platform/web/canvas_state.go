//go:build js && wasm

package web

import "github.com/goedui/goed/ui/renderer"

// Mirror only state owned by this backend. Save/restore must restore the mirror too.
type canvasState struct {
	font                      string
	fill, stroke              renderer.Color
	fillValid, strokeValid    bool
	lineWidth                 float32
	smoothing, smoothingValid bool
}

func (c *canvasContext) colorCSS(col renderer.Color) string {
	if css, ok := c.colors[col]; ok {
		return css
	}
	if c.colors == nil {
		c.colors = make(map[renderer.Color]string)
	} else if len(c.colors) >= 256 {
		clear(c.colors)
	}
	css := cssColor(col)
	c.colors[col] = css
	return css
}

func (c *canvasContext) fillColor(col renderer.Color) {
	if !c.state.fillValid || c.state.fill != col {
		c.ctx.Set("fillStyle", c.colorCSS(col))
		c.state.fill, c.state.fillValid = col, true
	}
}

func (c *canvasContext) strokeColor(col renderer.Color, width float32) {
	if !c.state.strokeValid || c.state.stroke != col {
		c.ctx.Set("strokeStyle", c.colorCSS(col))
		c.state.stroke, c.state.strokeValid = col, true
	}
	if c.state.lineWidth != width {
		c.ctx.Set("lineWidth", width)
		c.state.lineWidth = width
	}
}

func (c *canvasContext) smoothImages(enabled bool) {
	if !c.state.smoothingValid || c.state.smoothing != enabled {
		c.ctx.Set("imageSmoothingEnabled", enabled)
		c.state.smoothing, c.state.smoothingValid = enabled, true
	}
}

func (c *canvasContext) saveState() {
	c.ctx.Call("save")
	c.state.font = c.lastFont
	c.states = append(c.states, c.state)
}

func (c *canvasContext) restoreState() {
	c.ctx.Call("restore")
	i := len(c.states) - 1
	if i < 0 {
		c.state = canvasState{}
		c.lastFont = ""
		return
	}
	c.state = c.states[i]
	c.states = c.states[:i]
	c.lastFont = c.state.font
}
