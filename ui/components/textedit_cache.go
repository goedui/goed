package components

import "github.com/goedui/goed/ui/renderer"

type layoutStyleKey struct {
	family             string
	size, spacing, dpi float32
	weight             int
	italic, nowrap     bool
	tabSize            int
}

// Text and width alone cannot identify a layout after a font or DPI change.
func prepareLayoutStyle(ctx renderer.Context, st *editState, style renderer.TextStyle) {
	if st == nil {
		return
	}
	key := layoutStyleKey{style.FontFamily, style.FontSize, style.LineSpacing, ctx.DPI(), style.Weight, style.Italic, style.NoWrap, style.CodeTabSize}
	if st.layoutStyle != key {
		st.dropLayout()
		st.glyphW = nil
		st.glyphLineH = 0
		st.contentWFor = ""
		st.layoutStyle = key
	}
}

func cachedLayout(st *editState, text string, wrapW float32, lineH ...float32) *inputLayout {
	if st == nil {
		return nil
	}
	if layoutReusable(st.layout, text, wrapW, lineH) {
		return st.layout
	}
	for _, cached := range st.layouts {
		if layoutReusable(cached, text, wrapW, lineH) {
			st.layout = cached
			return cached
		}
	}
	return nil
}

func layoutReusable(lay *inputLayout, text string, wrapW float32, lineH []float32) bool {
	if lay == nil || lay.text != text || lay.wrapW != wrapW {
		return false
	}
	if len(lineH) > 0 && lay.lineH != lineH[0] {
		return false
	}
	return true
}

func glyphWidth(ctx renderer.Context, st *editState, r rune, style renderer.TextStyle) float32 {
	if st != nil {
		if st.glyphW == nil {
			st.glyphW = make(map[rune]float32, 128)
		}
		if w, ok := st.glyphW[r]; ok {
			return w
		}
	}
	var w float32
	if r == '\t' && style.CodeTabSize > 0 {
		w = glyphWidth(ctx, st, ' ', style) * float32(style.CodeTabSize)
	} else {
		w, _ = ctx.MeasureText(string(r), 0, style)
	}
	if st != nil {
		st.glyphW[r] = w
	}
	return w
}
