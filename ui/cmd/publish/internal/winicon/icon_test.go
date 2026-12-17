package winicon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestPNGIconAndPreview(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	img.SetNRGBA(4, 5, color.NRGBA{R: 90, G: 120, B: 230, A: 255})
	var source bytes.Buffer
	png.Encode(&source, img)
	ico, err := Normalize(source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	entries, err := parse(ico)
	if err != nil || len(entries) != 1 {
		t.Fatal("invalid converted ICO", err)
	}
	if !bytes.Equal(Preview(ico), source.Bytes()) {
		t.Fatal("preview did not reuse project image")
	}
	again, err := Normalize(ico)
	if err != nil || !bytes.Equal(again, ico) {
		t.Fatal("ICO changed", err)
	}
	if len(group(entries)) != 20 {
		t.Fatal("bad group icon")
	}
}
func TestInvalidIcons(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("bad"), make([]byte, 22)} {
		if _, err := Normalize(data); err == nil {
			t.Fatal("accepted malformed icon")
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	var source bytes.Buffer
	png.Encode(&source, img)
	if _, err := Normalize(source.Bytes()); err == nil {
		t.Fatal("accepted non-square PNG")
	}
}
func TestDIBPreview(t *testing.T) {
	data := make([]byte, 48)
	binary.LittleEndian.PutUint32(data, 40)
	binary.LittleEndian.PutUint32(data[4:], 1)
	binary.LittleEndian.PutUint32(data[8:], 2)
	binary.LittleEndian.PutUint16(data[14:], 32)
	copy(data[40:], []byte{10, 20, 30, 255})
	img := decodeDIB(data)
	if img == nil || color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA) != (color.NRGBA{R: 30, G: 20, B: 10, A: 255}) {
		t.Fatal("DIB not decoded")
	}
}
