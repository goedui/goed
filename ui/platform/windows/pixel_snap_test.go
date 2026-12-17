//go:build windows

package windows

import (
	"math"
	"testing"
)

func TestPixelSnapAtCommonDPIs(t *testing.T) {
	// At 96 DPI (scale 1.0): pixel edges are integers, 1px stroke centers are n+0.5.
	if got := snapPixel(12.37, 96); got != 12 {
		t.Fatalf("snapPixel(12.37, 96) = %v, want 12", got)
	}
	if got := snapStrokeCenter(42.0, 96); got != 42.5 {
		t.Fatalf("snapStrokeCenter(42, 96) = %v, want 42.5", got)
	}
	rc, r, sw := snapStrokeRect(10, 20, 100, 30, 8, 1, 96)
	if rc.left != 10.5 || rc.top != 20.5 || rc.right != 109.5 || rc.bottom != 49.5 || r != 7.5 || sw != 1 {
		t.Fatalf("unexpected 96 DPI stroke rect: %+v r=%v sw=%v", rc, r, sw)
	}

	// At 144 DPI (scale 1.5): 1 device pixel = 2/3 DIP, center offset = 1/3 DIP.
	rc144, _, sw144 := snapStrokeRect(10, 20, 100, 30, 6, 1, 144)
	if math.Abs(float64(sw144*1.5-1)) > 1e-4 {
		t.Fatalf("144 DPI hairline width should be 1 physical px, got %v DIP", sw144)
	}
	px144 := float64(rc144.left) * 1.5
	if math.Abs(px144-math.Floor(px144)-0.5) > 1e-4 {
		t.Fatalf("144 DPI stroke left not on device pixel center: %v", rc144.left)
	}
	if rc144.left < 10 || rc144.right > 110 || rc144.top < 20 || rc144.bottom > 50 {
		t.Fatalf("stroke rect escaped layout bounds: %+v", rc144)
	}

	// At 192 DPI (scale 2.0): 2 physical pixels, outer/inner edges align to integer pixels.
	rc192, _, sw192 := snapStrokeRect(10, 20, 100, 30, 6, 1, 192)
	if sw192 != 1 || rc192.left != 10.5 || rc192.right != 109.5 {
		t.Fatalf("unexpected 192 DPI stroke rect: %+v sw=%v", rc192, sw192)
	}
}
