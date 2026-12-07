package components

import (
	"sort"
	"strconv"
	"strings"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

type codeEditorProps struct {
	props    runtime.Props
	language string
}

type CodeEditorOptions struct {
	Language        string
	Breakpoints     []int
	CurrentLine     int
	WordWrap        bool
	HideLineNumbers bool
	OnLineClick     func(int)
	OnCaretChange   func(int, int)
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
		originalScroll := p.OnScroll
		p.OnScroll = func(y float32) {
			if originalScroll != nil {
				originalScroll(y)
			}
			ctx.Invalidate()
		}
		area := Textarea(p)
		area.Attrs["codeLanguage"] = cfg.language
		area.Attrs["codeLogicalLines"] = true
		gutterWidth := float32(56)
		if marks.HideLineNumbers {
			gutterWidth = 18
		}
		gutter := Canvas(runtime.Props{ID: p.ID + "-gutter", Style: runtime.Style{Width: gutterWidth, Background: p.Style.Background}, OnPointerDown: func() {
			if marks.OnLineClick == nil {
				return
			}
			st := textareaState(p.ID)
			if st == nil || st.layout == nil {
				return
			}
			_, y := renderer.PointerPos()
			g := runtime.FindByID(renderer.LayoutRoot(), p.ID+"-gutter")
			if g == nil {
				return
			}
			line := int((y-g.Y-inputTopPad+st.scrollY)/st.layout.lineH) + 1
			if marks.WordWrap {
				off := st.layout.lineByteStart(line - 1)
				line = sort.Search(len(lineStarts), func(i int) bool { return lineStarts[i] > off })
			}
			if line > 0 {
				marks.OnLineClick(line)
			}
		}, OnPaint: func(c renderer.Context, x, y, w, h float32) {
			st := textareaState(p.ID)
			if st == nil || st.layout == nil || st.layout.lineH <= 0 {
				return
			}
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
						c.FillRoundedRect(x+2, y+inputTopPad+float32(line)*lineH-st.scrollY+lineH/2-4, 8, 8, 4, renderer.RGB(227, 83, 91))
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
		return HStack(runtime.Props{Style: runtime.Style{Flex: 1, Align: runtime.Stretch, Background: p.Style.Background}}, gutter, area)
	}
})

func paintCodeText(ctx renderer.Context, n *runtime.VNode, text string, x, y, w, h, lineH float32, style renderer.TextStyle) bool {
	language := renderer.AttrString(n, "codeLanguage")
	if language == "" {
		return false
	}
	lines := strings.Split(text, "\n")
	if !style.NoWrap {
		st := stateFor(n)
		if st.layout == nil {
			return false
		}
		lines = nil
		first := max(0, int(st.scrollY/lineH))
		last := min(st.layout.maxLine, first+int(n.H/lineH)+2)
		for line := first; line <= last; line++ {
			start := st.layout.lineByteStart(line)
			end := len(st.layout.text)
			if line < st.layout.maxLine {
				end = st.layout.lineByteStart(line + 1)
			}
			lines = append(lines, strings.TrimSuffix(st.layout.text[start:end], "\n"))
		}
		style.NoWrap = true
	}
	light := n.Style.Background.R+n.Style.Background.G+n.Style.Background.B > 1.5
	style.LineSpacing = lineH
	for _, line := range lines {
		if y > n.Y+n.H {
			break
		}
		if y+lineH >= n.Y {
			at := x
			for _, run := range highlightCode(line, language) {
				part := style
				part.Color = renderer.ColorFrom(run.Color)
				if light {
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
				width, _ := ctx.MeasureText(run.Text, 0, part)
				at += width
			}
		}
		y += lineH
	}
	return true
}
