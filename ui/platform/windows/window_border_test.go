//go:build windows

package windows

import "testing"

// DWM accepting an attribute must not skip the custom client outline.
func TestWindowBorderPaintsWithNativeAttributeSupport(t *testing.T) {
	// Cache a successful DWM setup so this path also runs on Windows 10.
	h := &host{
		active: true,
		border: windowBorder{colorSet: true, color: dwmwaColorNone},
	}
	if color := h.updateWindowBorder(); color.A != 1 {
		t.Fatalf("native attribute support suppressed the client outline: %+v", color)
	}
	if h.border.unsupported || h.border.color != dwmwaColorNone {
		t.Fatal("native outline must stay disabled to avoid a double border")
	}
}

func TestWindowBorderFollowsThemeAndWindowState(t *testing.T) {
	dark := false
	h := &host{
		opts:   Options{Dark: true, DarkMode: func() bool { return dark }},
		active: true,
		border: windowBorder{unsupported: true},
	}
	lightActive := h.updateWindowBorder()
	if lightActive.A != 1 || lightActive.R >= 1 || lightActive.G >= 1 || lightActive.B >= 1 {
		t.Fatalf("light windows need a visible outline against white: %+v", lightActive)
	}
	h.active = false
	lightInactive := h.updateWindowBorder()
	if lightInactive.A != 1 || lightInactive.R <= lightActive.R {
		t.Fatal("inactive light windows need a softer, visible outline")
	}
	dark = true
	darkInactive := h.updateWindowBorder()
	h.active = true
	darkActive := h.updateWindowBorder()
	if darkActive.A != 0 || darkInactive.A != 0 {
		t.Fatal("dark windows must not show a custom outline")
	}
	h.maximized = true
	if h.updateWindowBorder().A != 0 {
		t.Fatal("maximized windows must not show an outline")
	}
	h.maximized = false
	dark = false
	if h.updateWindowBorder().A != 1 {
		t.Fatal("restoring a window must restore its outline")
	}
	h.opts.NoWindowBorder = true
	if h.updateWindowBorder().A != 0 {
		t.Fatal("NoWindowBorder must suppress the outline")
	}
}
