//go:build windows

package windows

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestBitmapDecodedPNGUsesPremultipliedColors(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 128})
	img.SetNRGBA(1, 0, color.NRGBA{R: 38, G: 40, B: 44, A: 0})
	img.SetNRGBA(2, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 12)
	copyImageBGRA(got, decoded)
	want := []byte{25, 50, 100, 128, 0, 0, 0, 0, 50, 100, 200, 255}
	if !bytes.Equal(got, want) {
		t.Fatalf("decoded PNG BGRA = %v, want %v", got, want)
	}
}

func TestBitmapRGBAIsNotPremultipliedTwice(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 100, G: 50, B: 25, A: 128})
	got := make([]byte, 4)
	copyImageBGRA(got, img)
	if want := []byte{25, 50, 100, 128}; !bytes.Equal(got, want) {
		t.Fatalf("premultiplied image = %v, want %v", got, want)
	}
}
