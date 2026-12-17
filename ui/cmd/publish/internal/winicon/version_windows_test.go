//go:build windows

package winicon

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"
)

func TestStampWithMetaEmbedsIconAndVersionInfo(t *testing.T) {
	// Copy the current test binary as a valid PE target to stamp into.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "sample.exe")
	if err := os.WriteFile(target, data, 0755); err != nil {
		t.Fatal(err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	img.SetNRGBA(4, 5, color.NRGBA{R: 37, G: 99, B: 235, A: 255})
	var src bytes.Buffer
	if err := png.Encode(&src, img); err != nil {
		t.Fatal(err)
	}
	ico, err := Normalize(src.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	info := VersionInfo{
		FileDescription:  "测试应用",
		ProductName:      "测试产品",
		CompanyName:      "goed",
		FileVersion:      "1.2.3",
		ProductVersion:   "1.2.3",
		OriginalFilename: "sample.exe",
		InternalName:     "测试应用",
	}
	if err := StampWithMeta(target, ico, info); err != nil {
		t.Fatalf("StampWithMeta failed: %v", err)
	}

	// Verify Windows version.dll parses FileDescription and ProductName cleanly.
	verDLL := syscall.NewLazyDLL("version.dll")
	getSize := verDLL.NewProc("GetFileVersionInfoSizeW")
	getInfo := verDLL.NewProc("GetFileVersionInfoW")
	queryVal := verDLL.NewProc("VerQueryValueW")

	pathPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		t.Fatal(err)
	}
	var handle uint32
	sz, _, _ := getSize.Call(uintptr(unsafe.Pointer(pathPtr)), uintptr(unsafe.Pointer(&handle)))
	if sz == 0 {
		t.Fatal("GetFileVersionInfoSizeW returned 0: RT_VERSION missing or malformed")
	}
	buf := make([]byte, sz)
	ok, _, _ := getInfo.Call(uintptr(unsafe.Pointer(pathPtr)), 0, sz, uintptr(unsafe.Pointer(&buf[0])))
	if ok == 0 {
		t.Fatal("GetFileVersionInfoW failed")
	}

	readField := func(name string) string {
		sub, _ := syscall.UTF16PtrFromString(`\StringFileInfo\040904b0\` + name)
		var valPtr uintptr
		var valLen uint32
		r, _, _ := queryVal.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(sub)), uintptr(unsafe.Pointer(&valPtr)), uintptr(unsafe.Pointer(&valLen)))
		if r == 0 || valPtr == 0 || valLen == 0 {
			return ""
		}
		words := unsafe.Slice((*uint16)(unsafe.Pointer(valPtr)), valLen)
		return syscall.UTF16ToString(words)
	}

	if got := readField("FileDescription"); got != "测试应用" {
		t.Fatalf("FileDescription = %q, want %q", got, "测试应用")
	}
	if got := readField("ProductName"); got != "测试产品" {
		t.Fatalf("ProductName = %q, want %q", got, "测试产品")
	}
	if got := readField("CompanyName"); got != "goed" {
		t.Fatalf("CompanyName = %q, want %q", got, "goed")
	}
	if got := readField("FileVersion"); got != "1.2.3" {
		t.Fatalf("FileVersion = %q, want %q", got, "1.2.3")
	}
}
