package runtime

var keyModifiers struct{ ctrl, shift, alt bool }

func setKeyModifiers(e KeyEvent) {
	keyModifiers.ctrl, keyModifiers.shift, keyModifiers.alt = e.Ctrl, e.Shift, e.Alt
}

// KeyModifiers returns the modifiers from the most recent native key event.
func KeyModifiers() (ctrl, shift, alt bool) {
	return keyModifiers.ctrl, keyModifiers.shift, keyModifiers.alt
}
