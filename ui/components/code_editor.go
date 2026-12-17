package components

import (
	"sort"
	"strconv"

	"github.com/goedui/goed/ui/platform"
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

type codeEditorProps struct {
	props    runtime.Props
	language string
}

type CodeEditorOptions struct {
	Language              string
	Breakpoints           []int
	DisabledBreakpoints   []int
	UnverifiedBreakpoints []int
	TemporaryBreakpoints  []int
	CurrentLine           int
	WordWrap              bool
	HideLineNumbers       bool
	UndoByteLimit         int
	GutterWidth           float32
	LineHeight            float32
	TabSize               int
	IndependentScroll     bool
	OnLineClick           func(int)
	OnLineClickModifiers  func(int, bool, bool)
	OnLineContextMenu     func(int)
	OnLineMiddleClick     func(int)
	OnCaretChange         func(int, int)
	// Offsets are UTF-8 bytes in source text, independent of wrapping and scrolling.
	OnDefinition func(int)
	OnHover      func(offset int, x, y float32)
	// DefinitionRange returns the source range emphasized during Ctrl-hover, or an empty range.
	DefinitionRange func(offset int) (from, to int)
	DefinitionColor runtime.Color
}

func CodeEditorWith(p runtime.Props, options CodeEditorOptions) *runtime.VNode {
	p.State = options
	return CodeEditor(p, options.Language)
}

// CodeEditor retains the native text editor's IME, selection, undo and scroll state.
func CodeEditor(p runtime.Props, language string) *runtime.VNode {
	return runtime.H(codeEditorView, runtime.Props{Style: p.Style, State: codeEditorProps{p, language}})
}

var codeEditorView = runtime.Component(func(ctx *runtime.SetupContext) func() *runtime.VNode {
	var cachedText string
	var lineStarts []int
	return func() *runtime.VNode {
		cfg, _ := ctx.Attr("state").(codeEditorProps)
		p := cfg.props
		marks, _ := p.State.(CodeEditorOptions)
		text, _ := p.Value.(string)
		if lineStarts == nil || text != cachedText {
			cachedText = text
			lineStarts = []int{0}
			for i := 0; i < len(text); i++ {
				if text[i] == '\n' {
					lineStarts = append(lineStarts, i+1)
				}
			}
		}
		p.Style.Flex = 1
		p.Style.Width = 0
		p.Style.Height = 0
		if p.Style.FontFamily == "" {
			p.Style.FontFamily = "Consolas"
		}
		if p.Style.FontSize == 0 {
			p.Style.FontSize = 16
		}
		p.Nowrap = !marks.WordWrap
		p.Borderless = true
		gutterScroll := float32(-1)
		originalScroll := p.OnScroll
		p.OnScroll = func(y float32) {
			if originalScroll != nil {
				originalScroll(y)
			}
			// Caret reveal happens while painting the textarea, after the gutter.
			if y != gutterScroll {
				platform.RequestFrame()
			}
		}
		area := Textarea(p)
		if marks.LineHeight > 0 {
			area.Attrs["lineSpacing"] = marks.LineHeight
		}
		area.Attrs["codeLanguage"] = cfg.language
		if marks.TabSize > 0 && cfg.language != "" {
			area.Attrs["codeTabSize"] = min(marks.TabSize, 16)
		}
		area.Attrs["codeLogicalLines"] = true
		if marks.UndoByteLimit > 0 {
			area.Attrs["undoByteLimit"] = marks.UndoByteLimit
		}
		bindCodeNavigation(area, marks)
		gutterWidth := float32(56)
		if marks.GutterWidth > 0 {
			gutterWidth = marks.GutterWidth
		}
		if marks.HideLineNumbers {
			gutterWidth = 18
		}
		lineAt := func(x, y float32) int {
			if marks.OnLineClick == nil && marks.OnLineClickModifiers == nil && marks.OnLineContextMenu == nil && marks.OnLineMiddleClick == nil {
				return 0
			}
			st := textareaState(p.ID)
			if st == nil || st.layout == nil {
				return 0
			}
			g := runtime.FindByID(renderer.LayoutRoot(), p.ID+"-gutter")
			if g == nil {
				return 0
			}
			line := int((y-g.Y-inputTopPad+st.scrollY)/st.layout.lineH) + 1
			if marks.WordWrap {
				off := st.layout.lineByteStart(line - 1)
				line = sort.Search(len(lineStarts), func(i int) bool { return lineStarts[i] > off })
			}
			return line
		}
		gutter := Canvas(runtime.Props{ID: p.ID + "-gutter", Style: runtime.Style{Width: gutterWidth, Background: p.Style.Background}, OnPointerDown: func() {
			x, y := renderer.PointerPos()
			line := lineAt(x, y)
			if line < 1 {
				return
			}
			_, shift, alt := runtime.KeyModifiers()
			if marks.OnLineClickModifiers != nil {
				marks.OnLineClickModifiers(line, shift, alt)
			} else if marks.OnLineClick != nil {
				marks.OnLineClick(line)
			}
		}, OnMiddlePointer: func(x, y float32) {
			if line := lineAt(x, y); line > 0 && marks.OnLineMiddleClick != nil {
				marks.OnLineMiddleClick(line)
			}
		}, OnContextMenu: func(x, y float32) {
			if line := lineAt(x, y); line > 0 && marks.OnLineContextMenu != nil {
				marks.OnLineContextMenu(line)
			}
		}, OnPaint: func(c renderer.Context, x, y, w, h float32) {
			st := textareaState(p.ID)
			if st == nil || st.layout == nil || st.layout.lineH <= 0 {
				return
			}
			gutterScroll = st.scrollY
			lineH := st.layout.lineH
			first := max(0, int(st.scrollY/lineH))
			last := min(st.layout.maxLine, first+int(h/lineH)+2)
			style := renderer.TextStyle{FontFamily: p.Style.FontFamily, FontSize: p.Style.FontSize, Color: renderer.RGB(92, 98, 110), Align: renderer.AlignEnd, NoWrap: true, LineSpacing: lineH}
			c.PushClip(x, y, w, h)
			defer c.PopClip()
			active, _ := codeCaretLineCol(st)
			if marks.OnCaretChange != nil {
				line, col := codeCaretLineCol(st)
				marks.OnCaretChange(line, col)
			}
			for line := first; line <= last; line++ {
				logical, continuation := line, false
				if marks.WordWrap {
					off := st.layout.lineByteStart(line)
					logical = sort.Search(len(lineStarts), func(i int) bool { return lineStarts[i] > off }) - 1
					logical = max(0, logical)
					continuation = off != lineStarts[logical]
				}
				if marks.CurrentLine == logical+1 {
					c.FillRect(x, y+inputTopPad+float32(line)*lineH-st.scrollY, w, lineH, renderer.RGB(42, 69, 103))
				}
				for _, bp := range marks.Breakpoints {
					if bp == logical+1 && !continuation {
						color := renderer.RGB(227, 83, 91)
						if containsLine(marks.DisabledBreakpoints, bp) {
							color = renderer.RGB(118, 123, 132)
						} else if containsLine(marks.UnverifiedBreakpoints, bp) {
							color = renderer.RGB(235, 166, 52)
						} else if containsLine(marks.TemporaryBreakpoints, bp) {
							color = renderer.RGB(67, 165, 205)
						}
						c.FillRoundedRect(x+2, y+inputTopPad+float32(line)*lineH-st.scrollY+lineH/2-4, 8, 8, 4, color)
						break
					}
				}
				style.Color = renderer.RGB(92, 98, 110)
				if active == logical {
					style.Color = renderer.RGB(175, 179, 188)
				}
				if !marks.HideLineNumbers && !continuation {
					c.DrawText(strconv.Itoa(logical+1), x+4, y+inputTopPad+float32(line)*lineH-st.scrollY, w-14, lineH, style)
				}
			}
		}})
		gutter.Attrs["onWheel"] = area.Attrs["onWheel"]
		gutter.Attrs["wheelTarget"] = area
		block := HStack(runtime.Props{Style: runtime.Style{Flex: 1, Align: runtime.Stretch, Background: p.Style.Background}}, gutter, area)
		if marks.IndependentScroll {
			area.Attrs["scrollSurface"] = block
		}
		return block
	}
})

func containsLine(lines []int, line int) bool {
	for _, candidate := range lines {
		if candidate == line {
			return true
		}
	}
	return false
}

func paintCodeText(ctx renderer.Context, n *runtime.VNode, text string, x, y, w, h, lineH float32, style renderer.TextStyle) bool {
	language := renderer.AttrString(n, "codeLanguage")
	if language == "" || lineH <= 0 {
		return false
	}
	st := stateFor(n)
	if !style.NoWrap {
		if st.layout == nil || st.layout.lineH <= 0 {
			return false
		}
		first := max(0, int(st.scrollY/lineH))
		last := min(st.layout.maxLine, first+int(n.H/lineH)+2)
		for line := first; line <= last; line++ {
			start := st.layout.lineByteStart(line)
			end := st.layout.lineEnd(line)
			lineY := y + float32(line-first)*lineH
			if lineY > n.Y+n.H {
				break
			}
			if lineY+lineH >= n.Y && start <= end && end <= len(st.layout.text) {
				paintCodeLine(ctx, st.layout.text[start:end], x, lineY, w, lineH, style, language, n, st)
			}
		}
		return true
	}
	for start := 0; start <= len(text); {
		if y > n.Y+n.H {
			break
		}
		end := start
		for end < len(text) && text[end] != '\n' {
			end++
		}
		if y+lineH >= n.Y {
			paintCodeLine(ctx, text[start:end], x, y, w, lineH, style, language, n, st)
		}
		y += lineH
		if end == len(text) {
			break
		}
		start = end + 1
	}
	return true
}

func paintCodeLine(ctx renderer.Context, line string, x, y, w, lineH float32, style renderer.TextStyle, language string, n *runtime.VNode, st *editState) {
	light := n.Style.Background.R+n.Style.Background.G+n.Style.Background.B > 1.5
	style.LineSpacing = lineH
	style.NoWrap = true
	style.ViewportClipped = true
	at := x
	for _, run := range st.codeCache.runs(ctx, line, language, style) {
		part := style
		part.Color = renderer.ColorFrom(run.Color)
		if language == "md" || language == "markdown" || language == "mdown" {
			if run.Color == runtime.RGB(212, 212, 212) {
				part.Color = style.Color
			} else if light {
				switch run.Color {
				case runtime.RGB(207, 142, 109):
					part.Color = renderer.RGB(157, 71, 21)
				case runtime.RGB(106, 171, 115):
					part.Color = renderer.RGB(42, 122, 69)
				case runtime.RGB(86, 156, 214):
					part.Color = renderer.RGB(0, 74, 170)
				}
			}
		} else if light {
			switch run.Color {
			case runtime.RGB(106, 153, 85):
				part.Color = renderer.RGB(115, 120, 130)
			case runtime.RGB(206, 145, 120):
				part.Color = renderer.RGB(42, 122, 69)
			case runtime.RGB(86, 156, 214):
				part.Color = renderer.RGB(0, 74, 170)
			case runtime.RGB(181, 206, 168):
				part.Color = renderer.RGB(23, 124, 143)
			default:
				part.Color = style.Color
			}
		} else {
			switch run.Color {
			case runtime.RGB(106, 153, 85):
				part.Color = renderer.RGB(122, 126, 133)
			case runtime.RGB(206, 145, 120):
				part.Color = renderer.RGB(106, 171, 115)
			case runtime.RGB(86, 156, 214):
				part.Color = renderer.RGB(207, 142, 109)
			case runtime.RGB(181, 206, 168):
				part.Color = renderer.RGB(42, 172, 184)
			}
		}
		if language == "gitignore" {
			part.Color = renderer.RGB(123, 135, 154)
		}
		ctx.DrawText(run.Text, at, y, w+8192, lineH, part)
		at += run.width
	}
}
