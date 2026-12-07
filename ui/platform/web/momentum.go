package web

import "math"

const (
	velocityWindow = 100.0 // Milliseconds; old motion must not dominate a flick.
	minimumFling   = 0.08  // DIP/ms.
	maximumFling   = 6.0
	stopVelocity   = 0.02
	friction       = 0.0045
)

type motionSample struct{ position, time float64 }

type velocityTracker struct {
	samples [12]motionSample
	count   int
}

func (v *velocityTracker) add(position, time float64) {
	if v.count > 0 {
		last := v.samples[v.count-1]
		if time <= last.time {
			v.samples[v.count-1].position = position
			return
		}
		if v.count > 1 && (position-last.position)*(last.position-v.samples[v.count-2].position) < 0 {
			v.samples[0], v.count = last, 1
		}
	}
	for v.count > 1 && v.samples[1].time < time-velocityWindow {
		copy(v.samples[:], v.samples[1:v.count])
		v.count--
	}
	if v.count == len(v.samples) {
		copy(v.samples[:], v.samples[1:])
		v.count--
	}
	v.samples[v.count] = motionSample{position, time}
	v.count++
}

func (v *velocityTracker) release(time float64) float64 {
	if v.count < 2 || time-v.samples[v.count-1].time >= velocityWindow {
		return 0
	}
	last := v.samples[v.count-1]
	v.add(last.position, time)
	first := v.samples[0]
	duration := time - first.time
	if duration < 8 {
		return 0
	}
	return math.Max(-maximumFling, math.Min(maximumFling, (last.position-first.position)/duration))
}

type kineticScroll struct {
	active     bool
	horizontal bool
	x, y       float32
	velocity   float64
	lastTime   float64
}

func (k *kineticScroll) start(x, y float32, horizontal bool, velocity, time float64) {
	*k = kineticScroll{x: x, y: y, horizontal: horizontal, lastTime: time}
	if !math.IsNaN(velocity) && !math.IsInf(velocity, 0) && math.Abs(velocity) >= minimumFling {
		k.velocity = math.Max(-maximumFling, math.Min(maximumFling, velocity))
		k.active = true
	}
}

// Integrating exponential drag makes distance independent of refresh rate.
func (k *kineticScroll) step(time float64) (dx, dy float32) {
	if !k.active || time <= k.lastTime {
		return 0, 0
	}
	dt := time - k.lastTime
	k.lastTime = time
	if dt > 160 { // A suspended tab must not jump on its next animation frame.
		k.active = false
		return 0, 0
	}
	decay := math.Exp(-friction * dt)
	distance := float32(k.velocity * (1 - decay) / friction)
	k.velocity *= decay
	if math.Abs(k.velocity) < stopVelocity {
		k.active = false
	}
	if k.horizontal {
		return distance, 0
	}
	return 0, distance
}
