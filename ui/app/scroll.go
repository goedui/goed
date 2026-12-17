package app

import (
	"time"

	"github.com/goedui/goed/ui/components"
	"github.com/goedui/goed/ui/platform"
)

type wheelAnimation struct {
	components.WheelSmoother
	timer *time.Timer
}

// SmoothScrolling enables eased mouse wheel motion for native scroll containers
// and text editors. Touch gestures and custom wheel handlers stay immediate.
func (a *App) SmoothScrolling(enabled bool) *App {
	if a != nil {
		a.smoothScrolling = enabled
	}
	return a
}

// Only frame requests cross threads; offsets advance during Paint on the UI thread.
func (w *wheelAnimation) schedule(frameStart time.Time) {
	if !w.Active() {
		if w.timer != nil {
			w.timer.Stop()
		}
		return
	}
	// Schedule at 120Hz cadence; D2D VSync naturally paces to 60/120/144Hz monitors
	// and avoids Windows 15.6ms timer quantization dropping 60Hz animation to 32 FPS.
	delay := max(0, time.Second/120-time.Since(frameStart))
	if w.timer == nil {
		w.timer = time.AfterFunc(delay, platform.RequestFrame)
	} else {
		w.timer.Reset(delay)
	}
}

func (w *wheelAnimation) stop() {
	w.Cancel()
	if w.timer != nil {
		w.timer.Stop()
	}
}
