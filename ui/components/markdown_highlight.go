package components

import (
	"strings"

	"github.com/goedui/goed/ui/runtime"
)

func highlightMarkdown(line string) []TextRun {
	return highlightMarkdownWithColors(line, darkCodeColors)
}

func highlightMarkdownWithColors(line string, colors codeColors) []TextRun {
	trimmed := strings.TrimLeft(line, " ")
	if hashes := len(trimmed) - len(strings.TrimLeft(trimmed, "#")); hashes > 0 && hashes <= 6 && (len(trimmed) == hashes || trimmed[hashes] == ' ') {
		return []TextRun{{Text: line, Color: colors.markdownHeading}}
	}
	var runs []TextRun
	flush := func(text string, color runtime.Color) {
		if text != "" {
			runs = append(runs, TextRun{Text: text, Color: color})
		}
	}
	start := 0
	for i := 0; i < len(line); {
		end, color := i, colors.plain
		switch line[i] {
		case '`':
			count := 1
			for i+count < len(line) && line[i+count] == '`' {
				count++
			}
			end = len(line)
			if at := strings.Index(line[i+count:], line[i:i+count]); at >= 0 {
				end = i + count + at + count
			}
			color = colors.markdownLink
		case '[':
			if close := strings.Index(line[i:], "]("); close >= 0 {
				if right := strings.IndexByte(line[i+close+2:], ')'); right >= 0 {
					end = i + close + 3 + right
					color = colors.markdownLink
				}
			}
		case '*', '_':
			if right := strings.IndexByte(line[i+1:], line[i]); right > 0 {
				end = i + right + 2
				color = colors.markdownHeading
			}
		case '<':
			if right := strings.IndexByte(line[i:], '>'); right > 0 {
				end = i + right + 1
				color = colors.keyword
			}
		}
		if end > i {
			flush(line[start:i], colors.plain)
			flush(line[i:end], color)
			i, start = end, end
		} else {
			i++
		}
	}
	flush(line[start:], colors.plain)
	return runs
}
