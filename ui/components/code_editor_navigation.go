package components

import (
	"github.com/goedui/goed/ui/platform"
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

// TextOffsetAt uses the painted glyph layout without moving the caret or selection.
// Coordinates are in client DIP; false means padding, scrollbar or blank space.
func TextOffsetAt(n *runtime.VNode, x, y float32) (int, bool) {
	if n == nil || x < n.X+inputPad || y < n.Y+inputTopPad || x >= n.X+n.W-8 || y >= n.Y+n.H-8 {
		return 0, false
	}
	st := stateFor(n)
	if st.layout == nil || st.comp != "" || st.layout.lineH <= 0 {
		return 0, false
	}
	localY := y - n.Y - inputTopPad + st.scrollY
	line := int(localY / st.layout.lineH)
	if line < 0 || line > st.layout.maxLine {
		return 0, false
	}
	localX := x - n.X - inputPad - editorAlignOffset(n, st.layout, line) + st.scrollX
	end := st.layout.pointAtLineEnd(line)
	if localX < 0 || localX >= end.x {
		return 0, false
	}
	point := st.layout.pointAtXY(localX, localY)
	// Hit the glyph under the pointer, not the nearest insertion position to its right.
	if point.x > localX && point.off > st.layout.lineByteStart(line) {
		point = st.layout.pointAt(point.off - 1)
	}
	return clampCaret(st.value, st.valueOffsetFromDisplay(point.off)), true
}

func bindCodeNavigation(area *runtime.VNode, options CodeEditorOptions) {
	if options.DefinitionRange != nil {
		area.Attrs["codeDefinitionRange"] = options.DefinitionRange
		area.Attrs["codeDefinitionColor"] = options.DefinitionColor
	}
	if options.OnDefinition == nil && options.OnHover == nil && options.DefinitionRange == nil {
		return
	}
	baseClick := area.OnClick
	area.OnClick = func() {
		if baseClick != nil {
			baseClick()
		}
		ctrl, _, alt := runtime.KeyModifiers()
		x, y := renderer.PointerPos()
		if offset, ok := TextOffsetAt(area, x, y); ok && ctrl && !alt && options.OnDefinition != nil {
			options.OnDefinition(offset)
		}
	}
	if options.OnHover != nil || options.DefinitionRange != nil {
		area.Attrs["onPointerMove"] = func(x, y float32) {
			if options.DefinitionRange != nil {
				ctrl, _, _ := runtime.KeyModifiers()
				if ctrl {
					platform.RequestFrame()
				}
			}
			if options.OnHover == nil {
				return
			}
			if renderer.PointerDown() {
				options.OnHover(-1, x, y)
				return
			}
			offset, ok := TextOffsetAt(area, x, y)
			if !ok {
				offset = -1
			}
			options.OnHover(offset, x, y)
		}
		area.OnLeave = func() {
			if options.DefinitionRange != nil {
				platform.RequestFrame()
			}
			if options.OnHover != nil {
				options.OnHover(-1, 0, 0)
			}
		}
	}
}
