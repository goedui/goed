package renderer

import (
	"math"
	"sync/atomic"
)

var captionMetrics atomic.Uint64

// The painted strip and native hit testing must use the same DIP dimensions.
func SetCaptionMetrics(height, buttonWidth float32) {
	if height <= 0 || buttonWidth <= 0 {
		captionMetrics.Store(0)
		return
	}
	captionMetrics.Store(uint64(math.Float32bits(height))<<32 | uint64(math.Float32bits(buttonWidth)))
}

func CaptionMetrics() (height, buttonWidth float32) {
	value := captionMetrics.Load()
	if value == 0 {
		return TitleBarHeight, CaptionButtonWidth
	}
	return math.Float32frombits(uint32(value >> 32)), math.Float32frombits(uint32(value))
}
