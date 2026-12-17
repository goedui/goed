package components

import (
	"fmt"
	"strings"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestLargeCodeEditorHighlightsOnlyTheVisibleLines(t *testing.T) {
	const id = "large-code-highlight-test"
	defer ResetInputState(id)
	text := strings.Repeat("package main\n", 12000)
	props := runtime.Props{ID: id, Value: text, Style: runtime.Style{Flex: 1, FontSize: 14}}
	inst := runtime.MountWith(codeEditorView, func() {}, runtime.Props{State: codeEditorProps{props, "go"}})
	nodes := inst.Render()
	ctx := &mockContext{w: 700, h: 240}
	paint := func() { renderer.PaintTree(ctx, nodes, theme.Dark) }
	paint()
	area := runtime.FindByID(nodes, id)
	if area == nil {
		t.Fatal("code editor textarea was not laid out")
	}
	st := textareaState(id)
	if st == nil || st.layout == nil || !st.layout.sparse() {
		t.Fatal("large document did not use sparse line layout")
	}
	line := max(0, st.layout.maxLine-5)
	st.scrollY = float32(line) * st.layout.lineH
	ctx.draws = nil
	ctx.texts = nil
	paint()
	keywords, maxY := 0, area.Y+area.H+1
	for _, draw := range ctx.draws {
		if draw.text == "package" || draw.text == "main" {
			keywords++
			if draw.y+draw.h <= area.Y || draw.y >= maxY {
				t.Fatalf("highlighted row escaped viewport: y=%.1f viewport=%.1f..%.1f", draw.y, area.Y, maxY)
			}
		}
	}
	if keywords == 0 {
		t.Fatalf("visible source lines were not syntax highlighted, draws=%v", formattedDraws(ctx.draws))
	}
	if len(ctx.draws) > 80 {
		t.Fatalf("large document painted %d text runs for one viewport", len(ctx.draws))
	}
}

func TestWrappedCodeEditorPaintsVisibleSourceWithDenseLayout(t *testing.T) {
	const id = "wrapped-code-highlight-test"
	defer ResetInputState(id)
	text := strings.Repeat("var value = \"abcdefghijk\"; ", 8) + "\n// tail"
	options := CodeEditorOptions{Language: "go", WordWrap: true}
	props := runtime.Props{ID: id, Value: text, State: options, Style: runtime.Style{Flex: 1, FontSize: 14}}
	inst := runtime.MountWith(codeEditorView, func() {}, runtime.Props{State: codeEditorProps{props, "go"}})
	nodes := inst.Render()
	ctx := &mockContext{w: 220, h: 160}
	renderer.PaintTree(ctx, nodes, theme.Dark)
	st := textareaState(id)
	if st == nil || st.layout == nil || st.layout.sparse() || st.layout.maxLine < 5 {
		t.Fatal("fixture did not use a wrapped dense layout")
	}
	for _, draw := range ctx.draws {
		if draw.text == "var" && draw.style.NoWrap {
			return
		}
	}
	t.Fatal("wrapped viewport lost its highlighted source text")
}

func TestCodePaintCacheRefreshesWidthsAfterFontChange(t *testing.T) {
	ctx := &countingMeasure{w: 600, h: 240}
	var cache codeLineCache
	style := renderer.TextStyle{FontFamily: "Consolas", FontSize: 14, NoWrap: true}
	first := cache.runs(ctx, "package main", "go", style)
	if len(first) == 0 {
		t.Fatal("source line produced no paint runs")
	}
	before := ctx.n
	cache.runs(ctx, "package main", "go", style)
	if ctx.n != before {
		t.Fatal("unchanged source was measured again")
	}
	style.FontSize = 28
	updated := cache.runs(ctx, "package main", "go", style)
	if updated[0].width != first[0].width*2 {
		t.Fatalf("font change retained old token positions: %.1f -> %.1f", first[0].width, updated[0].width)
	}
}

func TestCodeEditorTabWidthTracksCaretAndPaint(t *testing.T) {
	ctx := &mockContext{w: 600, h: 240}
	st := &editState{}
	for _, size := range []int{2, 8} {
		style := renderer.TextStyle{FontFamily: "Consolas", FontSize: 14, NoWrap: true, CodeTabSize: size}
		layout := layoutText(ctx, st, "\tx", 0, style)
		space, _ := ctx.MeasureText(" ", 0, style)
		if x := layout.pointAt(1).x; x != space*float32(size) {
			t.Fatalf("tab size %d placed caret at %v", size, x)
		}
		var drawn string
		for _, run := range st.codeCache.runs(ctx, "\tx", "go", style) {
			drawn += run.Text
		}
		if drawn != strings.Repeat(" ", size)+"x" || layout.text != "\tx" {
			t.Fatalf("tab size %d drew %q, source %q", size, drawn, layout.text)
		}
	}
}

func TestDenseLayoutUsesIndexedLineOffsets(t *testing.T) {
	ctx := &mockContext{w: 700, h: 400}
	text := strings.Repeat("x\n", 1000)
	st := &editState{}
	lay := layoutText(ctx, st, text, 0, renderer.TextStyle{FontFamily: "Consolas", FontSize: 14, NoWrap: true})
	if lay.sparse() {
		t.Fatal("fixture unexpectedly used sparse layout")
	}
	for line := 0; line <= lay.maxLine; line++ {
		want := min(len(text), line*2)
		if got := lay.lineByteStart(line); got != want {
			t.Fatalf("line %d starts at byte %d, want %d", line, got, want)
		}
		if got := lay.lineForOffset(want); got != line {
			t.Fatalf("byte %d resolves to line %d, want %d", want, got, line)
		}
	}
}

func TestVeryLongCodeLineSkipsTokenAndWidthExpansion(t *testing.T) {
	ctx := &countingMeasure{w: 600, h: 240}
	var cache codeLineCache
	line := strings.Repeat("x", codeLineLimit+1)
	runs := cache.runs(ctx, line, "go", renderer.TextStyle{FontFamily: "Consolas", FontSize: 14})
	if len(runs) != 1 || runs[0].Text != line || ctx.n != 0 || len(cache.lines) != 0 {
		t.Fatal("very long line allocated syntax tokens or measured a new width")
	}
}

func formattedDraws(draws []mockTextDraw) string {
	var b strings.Builder
	for _, draw := range draws {
		fmt.Fprintf(&b, "%q@%.0f ", draw.text, draw.y)
	}
	return b.String()
}

func BenchmarkCodeEditorScroll(b *testing.B) {
	const id = "code-editor-scroll-benchmark"
	defer ResetInputState(id)
	var source strings.Builder
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&source, "var source%d = fmt.Sprintf(\"row %%d\", %d) // line %d\n", i, i, i)
	}
	props := runtime.Props{ID: id, Value: source.String(), Style: runtime.Style{Flex: 1, FontFamily: "Consolas", FontSize: 14}}
	inst := runtime.MountWith(codeEditorView, func() {}, runtime.Props{State: codeEditorProps{props, "go"}})
	nodes := inst.Render()
	ctx := &countingMeasure{w: 1200, h: 700}
	renderer.PaintTree(ctx, nodes, theme.Dark)
	st := textareaState(id)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st.scrollY = float32(5000+i%1000) * st.layout.lineH
		renderer.PaintTree(ctx, nodes, theme.Dark)
	}
}
