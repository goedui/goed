package components

import (
	"strings"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

const (
	codeCacheLines = 256
	codeCacheBytes = 1 << 20
	codeLineLimit  = 64 << 10
)

type codePaintRun struct {
	TextRun
	width float32
}

type codePaintLine struct {
	runs  []codePaintRun
	bytes int
}

type codeLineKey struct {
	text, language string
}

type codeLineCache struct {
	style layoutStyleKey
	lines map[codeLineKey]codePaintLine
	order []codeLineKey
	next  int
	bytes int
}

func (cache *codeLineCache) runs(ctx renderer.Context, line, language string, style renderer.TextStyle) []codePaintRun {
	if len(line) > codeLineLimit {
		return []codePaintRun{{TextRun: TextRun{Text: line, Color: runtime.RGB(212, 212, 212)}}}
	}
	keyStyle := layoutStyleKey{style.FontFamily, style.FontSize, style.LineSpacing, ctx.DPI(), style.Weight, style.Italic, true, style.CodeTabSize}
	if cache.style != keyStyle {
		*cache = codeLineCache{style: keyStyle}
	}
	key := codeLineKey{line, language}
	if entry, ok := cache.lines[key]; ok {
		return entry.runs
	}
	// Highlighting may return slices of the input; detach the entire cached line.
	line = strings.Clone(line)
	tokens := highlightCode(line, language)
	runs := make([]codePaintRun, len(tokens))
	for i, token := range tokens {
		if style.CodeTabSize > 0 && strings.IndexByte(token.Text, '\t') >= 0 {
			token.Text = strings.ReplaceAll(token.Text, "\t", strings.Repeat(" ", style.CodeTabSize))
		}
		width, _ := ctx.MeasureText(token.Text, 0, style)
		runs[i] = codePaintRun{token, width}
	}
	cost := 2*len(line) + 48*len(runs)
	if style.CodeTabSize > 0 {
		cost += strings.Count(line, "\t") * style.CodeTabSize
	}
	if cost > codeCacheBytes/4 || len(line) == 0 {
		return runs
	}
	if cache.lines == nil {
		cache.lines = make(map[codeLineKey]codePaintLine)
	}
	for len(cache.order) > 0 && cache.bytes+cost > codeCacheBytes {
		cache.evict()
	}
	key.text = line
	if len(cache.order) < codeCacheLines {
		cache.order = append(cache.order, key)
	} else {
		cache.bytes -= cache.lines[cache.order[cache.next]].bytes
		delete(cache.lines, cache.order[cache.next])
		cache.order[cache.next] = key
		cache.next = (cache.next + 1) % codeCacheLines
	}
	cache.lines[key] = codePaintLine{runs, cost}
	cache.bytes += cost
	return runs
}

func (cache *codeLineCache) evict() {
	index := len(cache.order) - 1
	key := cache.order[index]
	cache.bytes -= cache.lines[key].bytes
	delete(cache.lines, key)
	cache.order[index] = codeLineKey{}
	cache.order = cache.order[:index]
	if cache.next >= len(cache.order) {
		cache.next = 0
	}
}
