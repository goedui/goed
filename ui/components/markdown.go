package components

import (
	"fmt"
	"github.com/goedui/goed/ui/platform"
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"strings"
)

var markdownParser = goldmark.New(goldmark.WithExtensions(extension.GFM))

func init() {
	renderer.Register("markdown-cell", renderer.Widget{
		Measure: measureVStack, Layout: layoutVStack, Paint: paintMarkdownCell,
	})
	renderer.Register("markdown-code", renderer.Widget{
		Measure: measureVStack, Layout: layoutMarkdownCode, Paint: paintMarkdownCode,
	})
}

// Markdown renders native GFM blocks. OnSelect receives clicked link URLs.
func Markdown(p runtime.Props, source string) *runtime.VNode {
	data := []byte(source)
	doc := markdownParser.Parser().Parse(text.NewReader(data))
	var onLink func(string)
	onLink, _ = p.OnSelect.(func(string))
	if p.Style.Gap <= 0 {
		p.Style.Gap = 12
	}
	p.Style.Align = runtime.Stretch
	return VStack(p, markdownBlocks(doc, data, onLink))
}

func markdownBlocks(parent ast.Node, data []byte, onLink func(string)) []*runtime.VNode {
	var nodes []*runtime.VNode
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		if node := markdownBlock(child, data, onLink); node != nil {
			node.Attrs["markdownKind"] = child.Kind().String()
			node.Attrs["markdownOffset"] = markdownOffset(child)
			if heading, ok := child.(*ast.Heading); ok {
				node.Attrs["markdownLevel"] = heading.Level
			}
			nodes = append(nodes, node)
		}
	}
	return nodes
}

// Source anchors let editors link native preview blocks to wrapped source lines.
func markdownOffset(n ast.Node) int {
	if n.Type() != ast.TypeInline && n.Lines().Len() > 0 {
		return n.Lines().At(0).Start
	}
	if text, ok := n.(*ast.Text); ok {
		return text.Segment.Start
	}
	if child := n.FirstChild(); child != nil {
		return markdownOffset(child)
	}
	return 0
}

func markdownBlock(node ast.Node, data []byte, onLink func(string)) *runtime.VNode {
	switch n := node.(type) {
	case *ast.Heading:
		sizes := []float32{24, 20, 17, 15, 14, 13}
		return RichText(runtime.Props{Style: runtime.Style{FontSize: sizes[n.Level-1], Weight: 600}}, markdownInline(n, data, TextRun{}, onLink)...)
	case *ast.Paragraph, *ast.TextBlock:
		return RichText(runtime.Props{}, markdownInline(n, data, TextRun{}, onLink)...)
	case *ast.FencedCodeBlock:
		return markdownCode(string(n.Lines().Value(data)), string(n.Language(data)))
	case *ast.CodeBlock:
		return markdownCode(string(n.Lines().Value(data)), "")
	case *ast.Blockquote:
		return HStack(runtime.Props{Style: runtime.Style{Gap: 12, Align: runtime.Stretch}},
			Box(runtime.Props{Style: runtime.Style{Width: 3, Background: runtime.RGB(76, 76, 76)}}),
			VStack(runtime.Props{Style: runtime.Style{Flex: 1, Align: runtime.Stretch, Gap: 8, Color: runtime.RGB(157, 157, 157)}}, markdownBlocks(n, data, onLink)),
		)
	case *ast.List:
		var rows []*runtime.VNode
		index := n.Start
		for item := n.FirstChild(); item != nil; item = item.NextSibling() {
			mark := "•"
			if n.IsOrdered() {
				mark = fmt.Sprintf("%d.", index)
				index++
			}
			rows = append(rows, HStack(runtime.Props{Style: runtime.Style{Gap: 8, Align: runtime.Start}},
				runtime.Text(runtime.Props{Style: runtime.Style{Width: 20, FontSize: 13}}, mark),
				VStack(runtime.Props{Style: runtime.Style{Flex: 1, Gap: 6, Align: runtime.Stretch}}, markdownBlocks(item, data, onLink)),
			))
		}
		return VStack(runtime.Props{Style: runtime.Style{Gap: 6, Align: runtime.Stretch}}, rows)
	case *ast.ThematicBreak:
		return Divider(runtime.Props{Style: runtime.Style{Background: runtime.RGB(60, 60, 60)}})
	case *extast.Table:
		return markdownTable(n, data, onLink)
	case *ast.HTMLBlock:
		return runtime.Text(runtime.Props{Style: runtime.Style{FontFamily: "Consolas", FontSize: 12}}, string(n.Lines().Value(data)))
	default:
		if n.HasChildren() {
			return VStack(runtime.Props{Style: runtime.Style{Gap: 8}}, markdownBlocks(n, data, onLink))
		}
	}
	return nil
}

func markdownInline(parent ast.Node, data []byte, style TextRun, onLink func(string)) []TextRun {
	var runs []TextRun
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		run := style
		switch n := child.(type) {
		case *ast.Text:
			run.Text = string(n.Segment.Value(data))
			if n.HardLineBreak() {
				run.Text += "\n"
			} else if n.SoftLineBreak() {
				run.Text += " "
			}
			runs = append(runs, run)
		case *ast.String:
			run.Text = string(n.Value)
			runs = append(runs, run)
		case *ast.Emphasis:
			if n.Level == 2 {
				run.Bold = true
			} else {
				run.Italic = true
			}
			runs = append(runs, markdownInline(n, data, run, onLink)...)
		case *ast.CodeSpan:
			run.Code = true
			run.Text = string(n.Text(data))
			runs = append(runs, run)
		case *ast.Link:
			url := string(n.Destination)
			run.Color = runtime.RGB(77, 166, 255)
			run.Underline = true
			if onLink != nil {
				run.OnClick = func() { onLink(url) }
			}
			runs = append(runs, markdownInline(n, data, run, onLink)...)
		case *ast.AutoLink:
			url := string(n.URL(data))
			run.Text = string(n.Label(data))
			run.Color = runtime.RGB(77, 166, 255)
			run.Underline = true
			if onLink != nil {
				run.OnClick = func() { onLink(url) }
			}
			runs = append(runs, run)
		case *extast.Strikethrough:
			run.Strike = true
			runs = append(runs, markdownInline(n, data, run, onLink)...)
		case *extast.TaskCheckBox:
			run.Text = "☐ "
			if n.IsChecked {
				run.Text = "☑ "
			}
			runs = append(runs, run)
		case *ast.Image:
			run.Text = "[图片：" + string(n.Text(data)) + "]"
			runs = append(runs, run)
		default:
			runs = append(runs, markdownInline(n, data, run, onLink)...)
		}
	}
	return runs
}

func markdownCode(code, language string) *runtime.VNode {
	header := HStack(runtime.Props{Style: runtime.Style{Padding: 8, Align: runtime.Center}},
		runtime.Text(runtime.Props{Style: runtime.Style{Flex: 1, FontSize: 11}}, language),
		Button(runtime.Props{Icon: "copy", Title: "复制代码", Style: runtime.Style{Width: 24, Height: 22, Radius: 3}, OnClick: func() {
			if platform.ClipboardSet != nil {
				platform.ClipboardSet(strings.TrimSuffix(code, "\n"))
			}
		}}),
	)
	lines := strings.Split(strings.TrimSuffix(code, "\n"), "\n")
	var rows []*runtime.VNode
	for _, line := range lines {
		if line == "" {
			line = " "
		}
		rows = append(rows, RichText(runtime.Props{Style: runtime.Style{FontFamily: "Consolas", FontSize: 12, MinHeight: 20}}, highlightCode(line, language)...))
	}
	n := runtime.H("markdown-code", runtime.Props{
		Style: runtime.Style{Radius: 4, Align: runtime.Stretch},
	}, header, VStack(runtime.Props{Style: runtime.Style{Padding: 10, Gap: 0, Align: runtime.Stretch}}, rows))
	n.Attrs["language"] = language
	return n
}

func layoutMarkdownCode(ctx renderer.Context, n *runtime.VNode, x, y, w, h float32, style renderer.TextStyle, th theme.Theme) {
	if th.Background.A > 0 {
		n.Style.Background = th.Background
	}
	if th.Separator.A > 0 {
		n.Style.Border = th.Separator
	}
	if len(n.Children) > 0 {
		header := n.Children[0]
		header.Style.Background = th.Titlebar
		headerColor := th.TitlebarForeground
		if headerColor.A == 0 {
			headerColor = th.Foreground
		}
		if len(header.Children) > 0 {
			header.Children[0].Style.Color = headerColor
		}
		if len(header.Children) > 1 {
			button := header.Children[1]
			button.Style.Background = th.Titlebar
			button.Style.Border = th.Titlebar
			button.Style.Color = headerColor
		}
	}
	if len(n.Children) > 1 {
		body := n.Children[1]
		body.Style.Background = th.Background
		colors := darkCodeColors
		if !th.Dark {
			colors = lightCodeColors
		}
		language := renderer.AttrString(n, "language")
		for _, row := range body.Children {
			if row == nil || row.Tag != "richtext" {
				continue
			}
			row.Attrs["runs"] = highlightCodeWithColors(row.Text, language, colors)
		}
	}
	layoutVStack(ctx, n, x, y, w, h, style, th)
}

func paintMarkdownCode(ctx renderer.Context, n *runtime.VNode, style renderer.TextStyle, th theme.Theme) {
	paintVStack(ctx, n, style, th)
	if renderer.ColorSet(n.Style.Border) {
		ctx.DrawRect(n.X, n.Y, n.W, n.H, renderer.ColorFrom(n.Style.Border), 1)
	}
}

func markdownTable(table *extast.Table, data []byte, onLink func(string)) *runtime.VNode {
	var rows []*runtime.VNode
	for row := table.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []*runtime.VNode
		_, header := row.(*extast.TableHeader)
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			style := runtime.Style{
				Flex: 1, Padding: 8, MaxWidth: 320, Align: runtime.Stretch,
				Overflow: runtime.OverflowHidden,
			}
			content := RichText(runtime.Props{}, markdownInline(cell, data, TextRun{Bold: header}, onLink)...)
			node := runtime.H("markdown-cell", runtime.Props{Style: style}, content)
			node.Attrs["header"] = header
			cells = append(cells, node)
		}
		rows = append(rows, HStack(runtime.Props{Style: runtime.Style{Align: runtime.Stretch}}, cells))
	}
	return Table(runtime.Props{}, rows)
}

func paintMarkdownCell(ctx renderer.Context, n *runtime.VNode, style renderer.TextStyle, th theme.Theme) {
	if renderer.AttrBool(n, "header") {
		background := renderer.RGB(244, 245, 247)
		if th.Dark {
			background = renderer.RGB(43, 43, 43)
		}
		ctx.FillRect(n.X, n.Y, n.W, n.H, background)
	}
	renderer.PaintChildren(ctx, n, style, th)
	ctx.DrawRect(n.X, n.Y, n.W, n.H, renderer.ColorFrom(th.Separator), 1)
}
