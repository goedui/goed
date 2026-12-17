package bundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func testMeta() Metadata {
	return Metadata{Name: "测试应用", Version: "1.0", Publisher: "goed", ID: "test.app", Executable: "app.exe", Icon: "icon.ico"}
}
func makeBundle(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	app := filepath.Join(dir, "app.exe")
	os.WriteFile(app, []byte("MZapplication"), 0600)
	file, err := os.Create(filepath.Join(dir, "setup.exe"))
	if err != nil {
		t.Fatal(err)
	}
	file.Write([]byte("MZstub"))
	if err = Append(file, testMeta(), app, []byte("icon")); err != nil {
		t.Fatal(err)
	}
	file.Close()
	return file.Name()
}
func TestRoundTrip(t *testing.T) {
	r, err := Open(makeBundle(t))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if r.Meta != testMeta() {
		t.Fatal(r.Meta)
	}
	icon, err := r.Icon()
	if err != nil || string(icon) != "icon" {
		t.Fatalf("icon %q %v", icon, err)
	}
	dir := t.TempDir()
	if err = r.Extract(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "app.exe"))
	if err != nil || string(data) != "MZapplication" {
		t.Fatalf("app %q %v", data, err)
	}
	if err = r.Extract(dir); err == nil {
		t.Fatal("merged files")
	}
}
func TestCorruptionAndBounds(t *testing.T) {
	path := makeBundle(t)
	original, _ := os.ReadFile(path)
	mutations := map[string]func([]byte) []byte{
		"truncated": func(b []byte) []byte { return b[:len(b)-1] },
		"hash":      func(b []byte) []byte { b[15] ^= 1; return b },
		"magic":     func(b []byte) []byte { b[len(b)-footerSize] ^= 1; return b },
		"offset":    func(b []byte) []byte { binary.LittleEndian.PutUint64(b[len(b)-footerSize+16:], ^uint64(0)); return b },
		"length":    func(b []byte) []byte { binary.LittleEndian.PutUint64(b[len(b)-footerSize+24:], 1); return b },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			data := mutate(bytes.Clone(original))
			os.WriteFile(path, data, 0600)
			if r, err := Open(path); err == nil {
				r.Close()
				t.Fatal("accepted corrupt bundle")
			}
		})
	}
}
func TestRejectUnsafeZip(t *testing.T) {
	for _, name := range []string{"../escape.exe", "/absolute.exe", "sub/app.exe", "app.exe", "icon.ico"} {
		t.Run(name, func(t *testing.T) {
			var payload bytes.Buffer
			z := zip.NewWriter(&payload)
			meta, _ := json.Marshal(testMeta())
			for _, entry := range []struct {
				name string
				data []byte
			}{{"publish.json", meta}, {"app.exe", []byte("app")}, {"icon.ico", []byte("ico")}, {name, []byte("bad")}} {
				w, _ := z.Create(entry.name)
				w.Write(entry.data)
			}
			z.Close()
			data := append([]byte("MZ"), payload.Bytes()...)
			footer := make([]byte, footerSize)
			copy(footer, magic)
			binary.LittleEndian.PutUint64(footer[16:], 2)
			binary.LittleEndian.PutUint64(footer[24:], uint64(payload.Len()))
			hash := sha256.Sum256(payload.Bytes())
			copy(footer[32:], hash[:])
			path := filepath.Join(t.TempDir(), "bad.exe")
			os.WriteFile(path, append(data, footer...), 0600)
			if r, err := Open(path); err == nil {
				r.Close()
				t.Fatal("accepted unsafe/duplicate entry")
			}
		})
	}
}
func TestWindowsNames(t *testing.T) {
	for _, name := range []string{"..", "CON.exe", "a/b", "a\\b", "a:b", "x.", "x ", "", "LPT1.lnk", "a\n"} {
		if SafeName(name) == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, name := range []string{"微信", "my app", "wx.exe"} {
		if err := SafeName(name); err != nil {
			t.Errorf("rejected %q: %v", name, err)
		}
	}
}
