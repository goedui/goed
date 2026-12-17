//go:build windows

package windows

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateFontCollectionUsesDirectWrite(t *testing.T) {
	defer ReleaseFontFiles()
	path := filepath.Join(os.Getenv("WINDIR"), "Fonts", "consola.ttf")
	if _, err := os.Stat(path); err != nil {
		t.Skip("Consolas test fixture not installed")
	}
	if err := RegisterFontFiles([]string{path}); err != nil {
		t.Fatal(err)
	}
	withDWrite(t, func(factory com) {
		collection := privateFontCollection("Consolas")
		if collection == 0 || !familyInstalled(factory, "Consolas") {
			t.Fatal("private font was not registered with DirectWrite")
		}
		locale := []uint16{0}
		format, err := createTextFormatWithCollection(factory, collection, utf16Ptr("Consolas"), 14, 400, 0, &locale[0])
		if err != nil {
			t.Fatal(err)
		}
		release(format)
	})
	if err := RegisterFontFiles([]string{filepath.Join(t.TempDir(), "missing.ttf")}); err == nil {
		t.Fatal("missing font accepted")
	}
}
