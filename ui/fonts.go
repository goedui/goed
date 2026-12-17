package ui

import (
	"fmt"
	"github.com/goedui/goed/ui/platform"
)

// RegisterFontFiles makes bundled fonts available to the native text renderer.
// Call before Run. Fonts are private to this process and never installed system-wide.
func RegisterFontFiles(paths ...string) error {
	if platform.RegisterFontFiles == nil {
		return fmt.Errorf("private fonts are unavailable on this platform")
	}
	return platform.RegisterFontFiles(paths)
}
