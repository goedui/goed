package runtime

// PanGesture retains the scroll target during touch movement and momentum.
type PanGesture struct {
	Move     func(dx, dy float32) bool
	Contains func(x, y float32) bool
}
