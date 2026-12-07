//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"testing"
)

func TestClipboardDIBScreenshotsDecodeCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		header, bpp, height, compression int
	}{
		{"24-bit bottom-up", 40, 24, 2, 0},
		{"32-bit top-down", 40, 32, -2, 0},
		{"DIBV5 bitfields", 124, 32, -2, 3},
		{"external bitfields", 40, 32, 2, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			offset := tc.header
			if tc.compression == 3 && tc.header == 40 {
				offset += 12
			}
			raw := make([]byte, offset+8)
			binary.LittleEndian.PutUint32(raw[0:], uint32(tc.header))
			binary.LittleEndian.PutUint32(raw[4:], 1)
			binary.LittleEndian.PutUint32(raw[8:], uint32(int32(tc.height)))
			binary.LittleEndian.PutUint16(raw[12:], 1)
			binary.LittleEndian.PutUint16(raw[14:], uint16(tc.bpp))
			binary.LittleEndian.PutUint32(raw[16:], uint32(tc.compression))
			if tc.compression == 3 {
				binary.LittleEndian.PutUint32(raw[40:], 0xff0000)
				binary.LittleEndian.PutUint32(raw[44:], 0xff00)
				binary.LittleEndian.PutUint32(raw[48:], 0xff)
			}
			red, blue := []byte{0, 0, 255, 0}, []byte{255, 0, 0, 0}
			if tc.height > 0 {
				copy(raw[offset:], blue)
				copy(raw[offset+4:], red)
			} else {
				copy(raw[offset:], red)
				copy(raw[offset+4:], blue)
			}
			encoded, err := dibToPNG(raw)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: 255}) {
				t.Fatalf("top pixel = %v", got)
			}
			if got := color.NRGBAModel.Convert(img.At(0, 1)); got != (color.NRGBA{B: 255, A: 255}) {
				t.Fatalf("bottom pixel = %v", got)
			}
		})
	}
}

func TestClipboardDIBRejectsInvalidSizesAndCompression(t *testing.T) {
	for _, size := range []int{0, 20, 40} {
		if _, err := dibToPNG(make([]byte, size)); err == nil {
			t.Fatal("invalid bitmap accepted")
		}
	}
	raw := make([]byte, 44)
	binary.LittleEndian.PutUint32(raw, 40)
	binary.LittleEndian.PutUint32(raw[4:], 1)
	binary.LittleEndian.PutUint32(raw[8:], 1)
	binary.LittleEndian.PutUint16(raw[14:], 32)
	binary.LittleEndian.PutUint32(raw[16:], 1)
	if _, err := dibToPNG(raw); err == nil {
		t.Fatal("compressed DIB accepted as raw pixels")
	}
}
