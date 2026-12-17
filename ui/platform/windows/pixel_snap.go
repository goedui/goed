//go:build windows

package windows

import "math"

func dpiScale(dpi float32) float32 {
	if dpi <= 0 {
		return 1
	}
	return dpi / 96
}

// snapPixel aligns a DIP coordinate to the nearest physical device pixel edge.
// Snapping text origins and 1px hairline fills prevents DirectWrite/Direct2D
// subpixel softening at standard and fractional DPI scales.
func snapPixel(v, dpi float32) float32 {
	s := dpiScale(dpi)
	return float32(math.Round(float64(v*s))) / s
}

// snapStrokeCenter aligns a 1px axis-aligned stroke onto a physical pixel center
// (n + 0.5 px) so Direct2D renders a crisp 1px line instead of a 2px gray blur.
func snapStrokeCenter(v, dpi float32) float32 {
	s := dpiScale(dpi)
	return (float32(math.Floor(float64(v*s))) + 0.5) / s
}

// snapHairlinePixels quantizes a logical 1px hairline to an integer physical pixel
// count: 1px at 96/120/144 DPI and 2px at 192 DPI, avoiding subpixel softening.
func snapHairlinePixels(strokeW, dpi float32) float32 {
	px := float32(math.Floor(float64(strokeW*dpiScale(dpi)) + 0.25))
	if px < 1 {
		return 1
	}
	return px
}

// snapStrokeAxis snaps an axis-aligned 1px hairline stroke coordinate and width
// so both edges land on integer device pixels across standard and fractional DPIs.
func snapStrokeAxis(v, strokeW, dpi float32) (coord, width float32) {
	if strokeW > 1.05 {
		return v, strokeW
	}
	s := dpiScale(dpi)
	px := snapHairlinePixels(strokeW, dpi)
	width = px / s
	if int(px)%2 == 1 {
		return snapStrokeCenter(v, dpi), width
	}
	return snapPixel(v, dpi), width
}

// snapStrokeRect insets a stroked rectangle onto crisp device-pixel boundaries so
// 1px borders stay inside their layout bounds and render uniformly on all four edges.
func snapStrokeRect(x, y, w, h, r, strokeW, dpi float32) (d2d1RectF, float32, float32) {
	if strokeW > 1.05 || w <= strokeW || h <= strokeW {
		inset := strokeW / 2
		rc := d2d1RectF{x + inset, y + inset, x + w - inset, y + h - inset}
		if r > 0 {
			r = max(0, r-inset)
		}
		return rc, r, strokeW
	}
	s := dpiScale(dpi)
	px := snapHairlinePixels(strokeW, dpi)
	sw := px / s
	half := sw / 2
	left := float32(math.Round(float64(x*s)))/s + half
	top := float32(math.Round(float64(y*s)))/s + half
	right := float32(math.Round(float64((x+w)*s)))/s - half
	bottom := float32(math.Round(float64((y+h)*s)))/s - half
	if right <= left {
		right = left + sw
	}
	if bottom <= top {
		bottom = top + sw
	}
	if r > 0 {
		r = max(0, r-half)
		maxR := min(right-left, bottom-top) / 2
		if r > maxR {
			r = maxR
		}
	}
	return d2d1RectF{left, top, right, bottom}, r, sw
}
