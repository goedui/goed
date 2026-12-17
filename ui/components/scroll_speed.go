package components

import (
	"sync"
	"time"
)

const (
	// Base mouse wheel travel per notch, upgraded to 1.2x of the legacy 60/48 DIP steps.
	wheelScrollStep = float32(72)
	wheelEditorStep = float32(57.6)

	wheelAccelWindowMs = float32(180)
	wheelAccelFastMs   = float32(35)
	wheelAccelMax      = float32(3.2)
)

// wheelAccelTracker scales wheel travel up smoothly when the user flicks the
// scroll wheel rapidly in the same direction, while preserving exact 1.0x base
// travel for single-notch or slow deliberate scrolling.
type wheelAccelTracker struct {
	targetID   string
	horizontal bool
	direction  float32
	lastAt     time.Time
	accel      float32
}

func (t *wheelAccelTracker) reset() {
	*t = wheelAccelTracker{}
}

func (t *wheelAccelTracker) multiplier(targetID string, horizontal bool, delta float32, now time.Time) float32 {
	if delta == 0 {
		return 1
	}
	sameRun := targetID != "" &&
		t.targetID == targetID &&
		t.horizontal == horizontal &&
		t.direction*delta > 0 &&
		!t.lastAt.IsZero()
	if !sameRun {
		t.targetID = targetID
		t.horizontal = horizontal
		t.direction = delta
		t.lastAt = now
		t.accel = 1
		return 1
	}
	dt := now.Sub(t.lastAt)
	t.lastAt = now
	t.direction = delta
	if dt == 0 {
		if t.accel < 1 {
			t.accel = 1
		}
		return t.accel
	}
	dtMs := float32(dt.Seconds() * 1000)
	if dtMs < 0 || dtMs > wheelAccelWindowMs {
		t.accel = 1
		return 1
	}
	cadence := (wheelAccelWindowMs - dtMs) / (wheelAccelWindowMs - wheelAccelFastMs)
	if cadence < 0 {
		cadence = 0
	} else if cadence > 1 {
		cadence = 1
	}
	if t.accel < 1 {
		t.accel = 1
	}
	target := float32(1.0) + 2.4*cadence
	next := t.accel*0.75 + target*0.25 + 0.18*cadence
	if next < 1 {
		next = 1
	}
	if next > wheelAccelMax {
		next = wheelAccelMax
	}
	t.accel = next
	return next
}

var (
	directWheelMu    sync.Mutex
	directWheelAccel wheelAccelTracker
)

func directWheelMultiplier(id string, horizontal bool, delta float32) float32 {
	directWheelMu.Lock()
	defer directWheelMu.Unlock()
	return directWheelAccel.multiplier(id, horizontal, delta, time.Now())
}

// ResetWheelAccel clears immediate wheel acceleration state (for tests or navigation resets).
func ResetWheelAccel() {
	directWheelMu.Lock()
	directWheelAccel.reset()
	directWheelMu.Unlock()
}
