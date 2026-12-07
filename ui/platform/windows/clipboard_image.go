//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"syscall"
	"unsafe"
)

const (
	cfDIB             = 8
	cfDIBV5           = 17
	maxClipboardBytes = 128 * 1024 * 1024
)

var procRegisterClipboardFormatW = modUser32.NewProc("RegisterClipboardFormatW")

// Prefer native PNG, then the DIB formats used by screenshot applications.
func ClipboardImage() ([]byte, bool) {
	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		return nil, false
	}
	defer procCloseClipboard.Call()
	name, _ := syscall.UTF16PtrFromString("PNG")
	pngFormat, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(name)))
	if pngFormat != 0 {
		if data := clipboardBytes(pngFormat); len(data) > 0 {
			if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 && cfg.Height > 0 && int64(cfg.Width)*int64(cfg.Height) <= 32*1024*1024 {
				return data, true
			}
		}
	}
	for _, format := range []uintptr{cfDIBV5, cfDIB} {
		if data := clipboardBytes(format); len(data) > 0 {
			if encoded, err := dibToPNG(data); err == nil && len(encoded) > 0 {
				return encoded, true
			}
		}
	}
	return nil, false
}

func clipboardBytes(format uintptr) []byte {
	avail, _, _ := procIsClipboardFormatAvailable.Call(format)
	if avail == 0 {
		return nil
	}
	h, _, _ := procGetClipboardData.Call(format)
	if h == 0 {
		return nil
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return nil
	}
	defer procGlobalUnlock.Call(h)
	size, _, _ := procGlobalSize.Call(h)
	if size == 0 || size > maxClipboardBytes {
		return nil
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(p)), size)
	buf := make([]byte, len(raw))
	copy(buf, raw)
	return buf
}

func dibToPNG(dib []byte) ([]byte, error) {
	if len(dib) < 40 {
		return nil, fmt.Errorf("dib too short")
	}
	header := binary.LittleEndian.Uint32(dib[0:4])
	if int(header) > len(dib) || header < 40 {
		return nil, fmt.Errorf("bad dib header")
	}
	w := int(int32(binary.LittleEndian.Uint32(dib[4:8])))
	h := int(int32(binary.LittleEndian.Uint32(dib[8:12])))
	bottomUp := h > 0
	if h < 0 {
		h = -h
	}
	if w <= 0 || h <= 0 || w > 16000 || h > 16000 || int64(w)*int64(h) > 32*1024*1024 {
		return nil, fmt.Errorf("bad dib size")
	}
	bpp := binary.LittleEndian.Uint16(dib[14:16])
	if bpp != 24 && bpp != 32 {
		return nil, fmt.Errorf("unsupported dib bpp")
	}
	compression := binary.LittleEndian.Uint32(dib[16:20])
	offset := int(header)
	if compression == 3 {
		maskOffset := 40
		if header == 40 {
			offset += 12
		}
		if len(dib) < maskOffset+12 || bpp != 32 || binary.LittleEndian.Uint32(dib[maskOffset:]) != 0xff0000 || binary.LittleEndian.Uint32(dib[maskOffset+4:]) != 0xff00 || binary.LittleEndian.Uint32(dib[maskOffset+8:]) != 0xff {
			return nil, fmt.Errorf("unsupported dib bitfields")
		}
	} else if compression != 0 {
		return nil, fmt.Errorf("unsupported dib compression")
	}
	if offset > len(dib) {
		return nil, fmt.Errorf("dib pixels truncated")
	}
	pixels := dib[offset:]
	stride := ((w*int(bpp) + 31) / 32) * 4
	if len(pixels) < stride*h {
		return nil, fmt.Errorf("dib pixels truncated")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcY := y
		if bottomUp {
			srcY = h - 1 - y
		}
		row := pixels[srcY*stride : srcY*stride+stride]
		for x := 0; x < w; x++ {
			i := x * int(bpp) / 8
			o := img.PixOffset(x, y)
			img.Pix[o+2] = row[i]
			img.Pix[o+1] = row[i+1]
			img.Pix[o] = row[i+2]
			img.Pix[o+3] = 255
			if bpp == 32 && row[i+3] != 0 {
				img.Pix[o+3] = row[i+3]
			}
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
