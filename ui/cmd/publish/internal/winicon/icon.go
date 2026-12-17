// Package winicon reuses project ICO/PNG icons without an external resource compiler.
package winicon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
)

type entry struct {
	header []byte
	data   []byte
}

func parse(data []byte) ([]entry, error) {
	if len(data) < 6 || binary.LittleEndian.Uint32(data[:4]) != 0x10000 {
		return nil, errors.New("需要有效的 ICO 或 PNG 图标")
	}
	n := int(binary.LittleEndian.Uint16(data[4:]))
	if n == 0 || n > 256 || 6+16*n > len(data) {
		return nil, errors.New("ICO 索引无效")
	}
	entries := make([]entry, 0, n)
	for i := 0; i < n; i++ {
		p := 6 + 16*i
		size, off := uint64(binary.LittleEndian.Uint32(data[p+8:])), uint64(binary.LittleEndian.Uint32(data[p+12:]))
		if size == 0 || off < uint64(6+16*n) || off+size > uint64(len(data)) {
			return nil, errors.New("ICO 图像边界无效")
		}
		entries = append(entries, entry{data[p : p+16], data[off : off+size]})
	}
	return entries, nil
}
func Normalize(data []byte) ([]byte, error) {
	if len(data) > 16<<20 {
		return nil, errors.New("图标不能超过 16 MB")
	}
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if cfg.Width != cfg.Height || cfg.Width < 1 || cfg.Width > 256 {
			return nil, errors.New("PNG 图标应为 1..256 像素的正方形")
		}
		out := make([]byte, 22)
		binary.LittleEndian.PutUint16(out[2:], 1)
		binary.LittleEndian.PutUint16(out[4:], 1)
		out[6], out[7] = byte(cfg.Width), byte(cfg.Height)
		binary.LittleEndian.PutUint16(out[10:], 1)
		binary.LittleEndian.PutUint16(out[12:], 32)
		binary.LittleEndian.PutUint32(out[14:], uint32(len(data)))
		binary.LittleEndian.PutUint32(out[18:], 22)
		return append(out, data...), nil
	}
	_, err := parse(data)
	return data, err
}
func group(entries []entry) []byte {
	out := make([]byte, 6+14*len(entries))
	binary.LittleEndian.PutUint16(out[2:], 1)
	binary.LittleEndian.PutUint16(out[4:], uint16(len(entries)))
	for i, e := range entries {
		p := 6 + 14*i
		copy(out[p:p+12], e.header[:12])
		binary.LittleEndian.PutUint16(out[p+12:], uint16(i+1))
	}
	return out
}

// Preview extracts PNG or common uncompressed 24/32-bit DIB ICO images for ui.Image.
func Preview(data []byte) []byte {
	entries, err := parse(data)
	if err != nil {
		return nil
	}
	var best []byte
	bestSize := 0
	for _, e := range entries {
		err = nil
		var img image.Image
		if bytes.HasPrefix(e.data, []byte("\x89PNG")) {
			cfg, configErr := png.DecodeConfig(bytes.NewReader(e.data))
			if configErr != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 256 || cfg.Height > 256 {
				continue
			}
			img, err = png.Decode(bytes.NewReader(e.data))
		} else {
			img = decodeDIB(e.data)
		}
		if img == nil || err != nil {
			continue
		}
		size := img.Bounds().Dx()
		if size <= bestSize {
			continue
		}
		var out bytes.Buffer
		if png.Encode(&out, img) == nil {
			best = out.Bytes()
			bestSize = size
		}
	}
	return best
}
func decodeDIB(data []byte) image.Image {
	if len(data) < 40 {
		return nil
	}
	header := int(binary.LittleEndian.Uint32(data))
	w := int(int32(binary.LittleEndian.Uint32(data[4:])))
	h := int(int32(binary.LittleEndian.Uint32(data[8:]))) / 2
	bits := int(binary.LittleEndian.Uint16(data[14:]))
	compression := binary.LittleEndian.Uint32(data[16:])
	if header < 40 || w <= 0 || h <= 0 || w > 256 || h > 256 || (bits != 24 && bits != 32) || compression != 0 {
		return nil
	}
	stride := ((w*bits + 31) / 32) * 4
	end := header + stride*h
	if end > len(data) {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	hasAlpha := false
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := header + (h-1-y)*stride + x*(bits/8)
			a := byte(255)
			if bits == 32 {
				a = data[p+3]
				if a != 0 {
					hasAlpha = true
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{R: data[p+2], G: data[p+1], B: data[p], A: a})
		}
	}
	maskStride := ((w + 31) / 32) * 4
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := img.PixOffset(x, y)
			if bits == 32 && !hasAlpha {
				img.Pix[p+3] = 255
			}
			if end+maskStride*h <= len(data) && data[end+(h-1-y)*maskStride+x/8]&(0x80>>uint(x%8)) != 0 {
				img.Pix[p+3] = 0
			}
		}
	}
	return img
}
