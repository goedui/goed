//go:build windows

package platform

import "github.com/goedui/goed/ui/platform/windows"

func init() { RegisterFontFiles = windows.RegisterFontFiles }
