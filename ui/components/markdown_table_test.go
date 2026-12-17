package components

import (
	"fmt"
	"strings"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestMarkdownTableWrapsAndAlignsColumns(t *testing.T) {
	path := strings.Repeat("internal/language-server/", 8) + "completion.go"
	source := "| 优先级 | 功能主线 | 需要完成的主要内容 | 基础与接口 | 上游参考范围 | 验收标准 |\n" +
		"| --- | --- | --- | --- | --- | --- |\n" +
		"| P1 | **编辑器与语言服务** | " + strings.Repeat("语言注册、语法高亮、补全、诊断与格式化。", 8) + " | `" + path + "` | [实现说明](https://example.com/docs) | " + strings.Repeat("验证所有功能正常。", 12) + " |\n" +
		"| P2 | 终端 | 短内容 | runtime | | 完成 |\n\n表格之后的正文。"
	for _, width := range []float32{1180, 760, 420} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			root := Markdown(runtime.Props{Style: runtime.Style{Flex: 1, FontSize: 14}}, source)
			ctx := &mockContext{w: width, h: 10000}
			renderer.PaintTree(ctx, []*runtime.VNode{root}, theme.Dark)
			grid := root.Children[0]
			if len(grid.Children) != 3 {
				t.Fatalf("table has %d rows", len(grid.Children))
			}
			header := grid.Children[0]
			for rowIndex, row := range grid.Children {
				if rowIndex > 0 {
					previous := grid.Children[rowIndex-1]
					if abs32(row.Y-previous.Y-previous.H) > .1 {
						t.Fatalf("row %d does not meet the previous row", rowIndex)
					}
				}
				for column, cell := range row.Children {
					reference := header.Children[column]
					if abs32(cell.X-reference.X) > .1 || abs32(cell.W-reference.W) > .1 {
						t.Fatalf("row %d column %d has different column bounds", rowIndex, column)
					}
					if abs32(cell.Y-row.Y) > .1 || abs32(cell.H-row.H) > .1 {
						t.Fatalf("row %d column %d border does not fill the row", rowIndex, column)
					}
					if cell.X+cell.W > grid.X+grid.W+.1 {
						t.Fatalf("row %d column %d extends beyond the table", rowIndex, column)
					}
					text := cell.Children[0]
					var content strings.Builder
					for _, fragment := range text.Attrs["fragments"].([]richFragment) {
						content.WriteString(fragment.text)
						if text.X+fragment.x+fragment.w > cell.X+cell.W-cell.Style.Padding+.6 ||
							text.Y+fragment.y+fragment.h > cell.Y+cell.H-cell.Style.Padding+.1 {
							t.Fatalf("row %d column %d text escapes its cell", rowIndex, column)
						}
					}
					if content.String() != text.Text {
						t.Fatalf("row %d column %d lost content", rowIndex, column)
					}
				}
			}
			if root.Children[1].Y < grid.Y+grid.H-.1 {
				t.Fatal("following paragraph overlaps the table")
			}
		})
	}
}

func TestTableShrinksLongColumnsWithinAvailableWidth(t *testing.T) {
	widths := distributeTableCols([]float32{90, 350, 1500, 90}, []float32{1, 1, 1, 1}, 0, 640)
	var total float32
	for _, width := range widths {
		if width < tableMinCol {
			t.Fatalf("column collapsed to %g", width)
		}
		total += width
	}
	if abs32(total-640) > .1 {
		t.Fatalf("column widths total %g, want 640", total)
	}
}

func TestMarkdownTableHeaderFollowsTheme(t *testing.T) {
	root := Markdown(runtime.Props{Style: runtime.Style{Flex: 1}}, "| Name | Value |\n| --- | --- |\n| item | 42 |")
	for _, th := range []theme.Theme{theme.Dark, theme.Light, theme.Dark} {
		ctx := &mockContext{w: 480, h: 240}
		renderer.PaintTree(ctx, []*runtime.VNode{root}, th)
		header := root.Children[0].Children[0].Children[0]
		background := renderer.RGB(244, 245, 247)
		if th.Dark {
			background = renderer.RGB(43, 43, 43)
		}
		found := false
		for _, fill := range ctx.fills {
			if fill.x == header.X && fill.y == header.Y && fill.w == header.W && fill.h == header.H {
				found = true
				if fill.c != background {
					t.Fatalf("%s header used the wrong background", th.Name)
				}
			}
		}
		if !found || len(ctx.strokes) == 0 || ctx.strokes[0].c != renderer.ColorFrom(th.Separator) {
			t.Fatalf("%s header fill or themed border missing", th.Name)
		}
		if len(ctx.draws) == 0 || ctx.draws[0].style.Color != renderer.ColorFrom(th.Foreground) {
			t.Fatalf("%s header used the wrong text color", th.Name)
		}
	}
}
