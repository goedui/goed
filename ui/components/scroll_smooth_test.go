package components

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func smoothTestList(t *testing.T, id string) []*runtime.VNode {
	t.Helper()
	ResetScroll(id)
	t.Cleanup(func() { ResetScroll(id) })
	return []*runtime.VNode{Scroll(runtime.Props{ID: id, Style: runtime.Style{Width: 300, Height: 100}},
		VStack(runtime.Props{Style: runtime.Style{Height: 2000}}))}
}

func paintSmoothTest(nodes []*runtime.VNode) {
	renderer.PaintTree(&mockContext{w: 300, h: 100}, nodes, theme.Dark)
}

func finishWheel(s *WheelSmoother, nodes []*runtime.VNode, now time.Time) {
	for i := 1; i <= 60 && s.Active(); i++ {
		s.Advance(nodes, now.Add(time.Duration(i)*time.Second/60))
		paintSmoothTest(nodes)
	}
}

func TestSmoothWheelAccumulatesDistanceAndReversesImmediately(t *testing.T) {
	const id = "smooth-accumulate"
	nodes := smoothTestList(t, id)
	paintSmoothTest(nodes)
	now := time.Unix(1000, 0)
	var s WheelSmoother
	if !s.Handle(nodes, 30, 30, -1, now) || !s.Handle(nodes, 30, 30, -0.5, now) {
		t.Fatal("wheel input was not accepted")
	}
	if ScrollOffset(id) != 0 {
		t.Fatal("wheel should animate instead of jumping")
	}
	s.Advance(nodes, now.Add(16*time.Millisecond))
	first := ScrollOffset(id)
	wantFirst := float32(1.5) * wheelScrollStep
	if first <= 0 || first >= wantFirst {
		t.Fatalf("first frame = %v, want between 0 and %v", first, wantFirst)
	}
	finishWheel(&s, nodes, now.Add(16*time.Millisecond))
	if s.Active() || ScrollOffset(id) != wantFirst {
		t.Fatalf("accumulated wheel distance = %v, want %v", ScrollOffset(id), wantFirst)
	}
	s.Handle(nodes, 30, 30, -4, now)
	s.Advance(nodes, now.Add(16*time.Millisecond))
	before := ScrollOffset(id)
	s.Handle(nodes, 30, 30, 0.5, now.Add(16*time.Millisecond))
	s.Advance(nodes, now.Add(32*time.Millisecond))
	if ScrollOffset(id) >= before {
		t.Fatal("reverse input kept moving in the old direction")
	}
	finishWheel(&s, nodes, now.Add(32*time.Millisecond))
	if math.Abs(float64(ScrollOffset(id)-(before-0.5*wheelScrollStep))) > .01 {
		t.Fatal("reversing retained the old queued distance")
	}
}

func TestSmoothWheelIsIndependentOfFrameRate(t *testing.T) {
	var offsets []float32
	for _, frames := range []int{3, 6, 12} {
		nodes := smoothTestList(t, "smooth-rate")
		paintSmoothTest(nodes)
		now := time.Unix(1000, 0)
		var s WheelSmoother
		s.Handle(nodes, 30, 30, -6, now)
		for i := 1; i <= frames; i++ {
			s.Advance(nodes, now.Add(time.Duration(i)*100*time.Millisecond/time.Duration(frames)))
		}
		offsets = append(offsets, ScrollOffset("smooth-rate"))
	}
	for _, offset := range offsets[1:] {
		if math.Abs(float64(offset-offsets[0])) > .001 {
			t.Fatalf("distance varies with frame rate: %v", offsets)
		}
	}
}

func TestSmoothWheelRetainsRerendersAndCancelsExternalNavigation(t *testing.T) {
	const id = "smooth-rebuild"
	nodes := smoothTestList(t, id)
	paintSmoothTest(nodes)
	now := time.Unix(1000, 0)
	var s WheelSmoother
	s.Handle(nodes, 30, 30, -3, now)
	s.Advance(nodes, now.Add(16*time.Millisecond))
	before := ScrollOffset(id)
	nodes = []*runtime.VNode{Scroll(runtime.Props{ID: id, Style: runtime.Style{Width: 300, Height: 100}},
		VStack(runtime.Props{Style: runtime.Style{Height: 2000}}))}
	paintSmoothTest(nodes)
	if !s.Advance(nodes, now.Add(32*time.Millisecond)) || ScrollOffset(id) <= before {
		t.Fatal("rerender interrupted motion")
	}
	SetScrollOffset(id, 500)
	if s.Advance(nodes, now.Add(48*time.Millisecond)) || s.Active() || ScrollOffset(id) != 500 {
		t.Fatal("animation overwrote a direct navigation")
	}
	s.Handle(nodes, 30, 30, -1, now)
	if s.Advance(nil, now.Add(time.Second)) || s.Active() {
		t.Fatal("removed containers kept animating")
	}
}

func TestSmoothWheelClampsAndChainsOnlyAtVisibleBoundary(t *testing.T) {
	inner := VStack(runtime.Props{ID: "smooth-inner", Style: runtime.Style{Height: 100, OverflowY: runtime.OverflowAuto}},
		VStack(runtime.Props{Style: runtime.Style{Height: 300}}))
	outer := Scroll(runtime.Props{ID: "smooth-outer", Style: runtime.Style{Height: 200}}, inner,
		VStack(runtime.Props{Style: runtime.Style{Height: 900}}))
	nodes := []*runtime.VNode{outer}
	for _, id := range []string{"smooth-inner", "smooth-outer"} {
		ResetScroll(id)
		t.Cleanup(func() { ResetScroll(id) })
	}
	paintSmoothTest(nodes)
	now := time.Unix(1000, 0)
	var s WheelSmoother
	s.Handle(nodes, 30, 30, -20, now)
	s.Handle(nodes, 30, 30, -20, now)
	finishWheel(&s, nodes, now)
	if ScrollOffset("smooth-inner") != ScrollMax("smooth-inner") || ScrollOffset("smooth-outer") != 0 {
		t.Fatal("pending distance escaped to the parent or overshot the boundary")
	}
	s.Handle(nodes, 30, 30, -1, now)
	finishWheel(&s, nodes, now)
	if ScrollOffset("smooth-outer") != wheelScrollStep {
		t.Fatalf("new wheel input at the visible boundary did not chain: got %.1f want %.1f", ScrollOffset("smooth-outer"), wheelScrollStep)
	}
}

func TestSmoothWheelReverseAtBoundaryCancelsPendingMotion(t *testing.T) {
	inner := VStack(runtime.Props{ID: "smooth-edge-inner", Style: runtime.Style{Height: 100, OverflowY: runtime.OverflowAuto}},
		VStack(runtime.Props{Style: runtime.Style{Height: 300}}))
	outer := Scroll(runtime.Props{ID: "smooth-edge-outer", Style: runtime.Style{Height: 200}}, inner,
		VStack(runtime.Props{Style: runtime.Style{Height: 900}}))
	nodes := []*runtime.VNode{outer}
	for _, id := range []string{"smooth-edge-inner", "smooth-edge-outer"} {
		ResetScroll(id)
		t.Cleanup(func() { ResetScroll(id) })
	}
	paintSmoothTest(nodes)
	SetScrollOffset("smooth-edge-outer", 50)
	now := time.Unix(1000, 0)
	var s WheelSmoother
	if !s.Handle(nodes, 30, 30, -1, now) || !s.Handle(nodes, 30, 30, 1, now.Add(time.Millisecond)) {
		t.Fatal("reverse input did not cancel pending boundary motion")
	}
	if s.Active() || ScrollOffset("smooth-edge-inner") != 0 || ScrollOffset("smooth-edge-outer") != 50 {
		t.Fatal("pending inner motion leaked reverse input to the parent")
	}
}

func TestSmoothWheelTextareaGutterAndDirectInput(t *testing.T) {
	const id = "smooth-code"
	t.Cleanup(func() { ResetInputState(id) })
	invalidations := 0
	inst := runtime.MountWith(codeEditorView, func() { invalidations++ }, runtime.Props{State: codeEditorProps{
		props: runtime.Props{ID: id, Value: strings.Repeat("package main\n", 300), Style: runtime.Style{Flex: 1}}, language: "go"}})
	t.Cleanup(inst.Unmount)
	nodes := inst.Render()
	paintSmoothTest(nodes)
	n := runtime.FindByID(nodes, id)
	gutter := runtime.FindByID(nodes, id+"-gutter")
	SetTextareaScrollY(id, 0)
	now := time.Unix(1000, 0)
	var s WheelSmoother
	s.Handle(nodes, gutter.X+5, gutter.Y+20, -2, now)
	finishWheel(&s, nodes, now)
	wantTwo := float32(2) * wheelEditorStep
	if math.Abs(float64(TextareaScrollY(id)-wantTwo)) > 0.05 {
		t.Fatalf("gutter wheel offset = %v, want %v", TextareaScrollY(id), wantTwo)
	}
	if invalidations != 0 {
		t.Fatalf("scrolling rebuilt the editor %d times", invalidations)
	}
	ResetWheelAccel()
	HandleWheel(nodes, gutter.X+5, gutter.Y+20, -1)
	wantThree := float32(3) * wheelEditorStep
	if math.Abs(float64(TextareaScrollY(id)-wantThree)) > 0.05 {
		t.Fatalf("direct gutter wheel did not reach the textarea: got %v want %v", TextareaScrollY(id), wantThree)
	}
	s.Handle(nodes, n.X+20, n.Y+20, -2, now)
	MoveCaret(n, 0, 0)
	if s.Advance(nodes, now.Add(time.Second)) || s.Active() {
		t.Fatal("caret navigation did not take over from wheel animation")
	}
}

func TestSmoothWheelCustomHandlersStayImmediate(t *testing.T) {
	calls := 0
	n := Canvas(runtime.Props{Style: runtime.Style{Flex: 1}, OnWheel: func(delta float32) bool {
		calls++
		return delta == -2
	}})
	nodes := []*runtime.VNode{n}
	paintSmoothTest(nodes)
	var s WheelSmoother
	if !s.Handle(nodes, 30, 30, -2, time.Now()) || calls != 1 || s.Active() {
		t.Fatal("custom wheel handler was delayed or split into animation frames")
	}
}

func TestWheelAccelerationScalesWithSpeedAndResets(t *testing.T) {
	nodes := smoothTestList(t, "smooth-accel")
	paintSmoothTest(nodes)

	// Slow scrolling (300ms apart): each notch moves exact 1.2x base step (72 DIP).
	now := time.Unix(2000, 0)
	var slow WheelSmoother
	for i := 0; i < 4; i++ {
		ts := now.Add(time.Duration(i) * 300 * time.Millisecond)
		slow.Handle(nodes, 30, 30, -1, ts)
		finishWheel(&slow, nodes, ts)
	}
	slowDist := ScrollOffset("smooth-accel")
	if math.Abs(float64(slowDist-4*wheelScrollStep)) > 0.1 {
		t.Fatalf("slow wheel distance = %.2f, want %.2f", slowDist, 4*wheelScrollStep)
	}

	// Fast scrolling (30ms apart): accelerates significantly faster than slow scrolling.
	ResetScroll("smooth-accel")
	paintSmoothTest(nodes)
	var fast WheelSmoother
	for i := 0; i < 4; i++ {
		ts := now.Add(time.Duration(i) * 30 * time.Millisecond)
		fast.Handle(nodes, 30, 30, -1, ts)
	}
	finishWheel(&fast, nodes, now.Add(120*time.Millisecond))
	fastDist := ScrollOffset("smooth-accel")
	if fastDist <= slowDist*1.6 {
		t.Fatalf("fast wheel did not accelerate enough: fast=%.1f slow=%.1f", fastDist, slowDist)
	}

	// Pause > 180ms resets acceleration back to 1.0x base step.
	beforePause := ScrollOffset("smooth-accel")
	tsAfterPause := now.Add(600 * time.Millisecond)
	fast.Handle(nodes, 30, 30, -1, tsAfterPause)
	finishWheel(&fast, nodes, tsAfterPause)
	if got := ScrollOffset("smooth-accel") - beforePause; math.Abs(float64(got-wheelScrollStep)) > 0.1 {
		t.Fatalf("wheel after pause = %.2f, want base %.2f", got, wheelScrollStep)
	}
}
