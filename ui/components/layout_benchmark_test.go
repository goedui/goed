package components

import (
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

// Repeated scrolling retains the tree but lays out rows and recollects hits.
func BenchmarkDirectoryLayout(b *testing.B) {
	rows := make([]*runtime.VNode, 300)
	for i := range rows {
		rows[i] = HStack(runtime.Props{Style: runtime.Style{Height: 90, Gap: 8}},
			VStack(runtime.Props{Style: runtime.Style{Flex: 1}},
				runtime.Text("Model station"), runtime.Text("Daily credit 0.1-0.3")),
			HStack(runtime.H("button", runtime.Props{OnClick: func() {}}, "Copy"),
				runtime.H("button", runtime.Props{OnClick: func() {}}, "Open")))
	}
	root := VStack(runtime.Props{Style: runtime.Style{OverflowY: runtime.OverflowAuto}}, rows)
	ctx := &mockContext{w: 390, h: 844}
	style := renderer.TextStyle{FontSize: 14}
	renderer.LayoutNode(ctx, root, 0, 0, 390, 844, style, theme.Light)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		renderer.LayoutNode(ctx, root, 0, 0, 390, 844, style, theme.Light)
		_ = runtime.CollectHits([]*runtime.VNode{root})
	}
}
