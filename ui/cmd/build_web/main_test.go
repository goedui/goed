package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/andybalholm/brotli"
)

func TestPackageScriptPreservesWasm(t *testing.T) {
	wasm := []byte("\x00asm\x01\x00\x00\x00")
	for i := 0; i < 1024; i++ {
		wasm = append(wasm, byte(i))
	}
	script, err := packageScript(wasm, "// unused\n globalThis.Go = class {};\n", brotli.DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(script, []byte{0xff, 0xfe}) || len(script)%2 != 0 {
		t.Fatal("script must remain UTF-16LE with a BOM")
	}
	units := make([]uint16, len(script)/2-1)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(script[2+i*2:])
	}
	js := string(utf16.Decode(units))
	if !strings.HasPrefix(js, "globalThis.Go=class{};;{let BrotliDecode=") || strings.Contains(js, "// unused") {
		t.Fatal("runtime was not compacted")
	}
	if !strings.HasSuffix(js, `");}`) {
		t.Fatal("unexpected bootstrap suffix")
	}
	end := len(js) - len(`");}`)
	start := strings.LastIndex(js[:end], `,"`) + 2
	sizeStart := strings.LastIndex(js[:start-2], "(") + 1
	size, err := strconv.Atoi(js[sizeStart : start-2])
	if err != nil {
		t.Fatal(err)
	}
	compressed := make([]byte, 0, size)
	var value uint32
	var bits uint
	for _, r := range js[start:end] {
		if r < 0x2800 || r > 0xa7ff {
			t.Fatalf("invalid packed code unit: %U", r)
		}
		value = value<<15 | uint32(r-0x2800)
		bits += 15
		for bits >= 8 && len(compressed) < size {
			bits -= 8
			compressed = append(compressed, byte(value>>bits))
		}
	}
	got, err := io.ReadAll(brotli.NewReader(bytes.NewReader(compressed)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, wasm) {
		t.Fatal("minification changed the packed WASM payload")
	}
}
