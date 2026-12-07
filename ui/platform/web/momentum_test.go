package web

import (
	"math"
	"testing"
)

func TestFlickSpeedAndReleasePause(t *testing.T) {
	var slow, fast velocityTracker
	for i := 0; i <= 6; i++ {
		slow.add(float64(i*10), float64(i*25))
		fast.add(float64(i*10), float64(i*10))
	}
	slowSpeed, fastSpeed := slow.release(150), fast.release(60)
	if fastSpeed <= slowSpeed*2 || math.Abs(slowSpeed-.4) > .01 {
		t.Fatalf("speed must use movement time: slow=%g fast=%g", slowSpeed, fastSpeed)
	}
	if got := fast.release(161); got != 0 {
		t.Fatalf("holding before release should remove momentum: %g", got)
	}
}

func TestReverseFlickUsesLatestDirection(t *testing.T) {
	var v velocityTracker
	v.add(0, 0)
	v.add(100, 20)
	v.add(160, 40)
	v.add(130, 60)
	v.add(110, 80)
	if speed := v.release(80); speed >= 0 {
		t.Fatalf("reversing direction should reverse momentum: %g", speed)
	}
}

func TestMomentumDistanceIsFrameRateIndependent(t *testing.T) {
	distance := func(hz float64) float64 {
		var k kineticScroll
		k.start(100, 200, false, 1, 0)
		var total float64
		for now := 1000 / hz; k.active && now < 4000; now += 1000 / hz {
			x, y := k.step(now)
			if x != 0 || y < 0 {
				t.Fatalf("vertical momentum changed direction: %g, %g", x, y)
			}
			total += float64(y)
		}
		if k.active {
			t.Fatal("momentum did not settle")
		}
		return total
	}
	a, b := distance(60), distance(120)
	if math.Abs(a-b) > 1 || a < 200 || a > 230 {
		t.Fatalf("refresh rate changed scroll distance: 60Hz=%g 120Hz=%g", a, b)
	}
}

func TestMomentumSlowsAndStopsAfterSuspension(t *testing.T) {
	var k kineticScroll
	k.start(0, 0, true, -2, 100)
	x1, y1 := k.step(116)
	x2, y2 := k.step(132)
	if y1 != 0 || y2 != 0 || x1 >= 0 || math.Abs(float64(x2)) >= math.Abs(float64(x1)) {
		t.Fatal("horizontal fling must decelerate without changing direction")
	}
	if x, y := k.step(1000); x != 0 || y != 0 || k.active {
		t.Fatal("resuming after a long pause must not jump")
	}
	k.start(0, 0, false, minimumFling/2, 0)
	if k.active {
		t.Fatal("small motion should not start momentum")
	}
	k.start(0, 0, false, math.Inf(1), 0)
	if k.active {
		t.Fatal("invalid speed should not start momentum")
	}
}
