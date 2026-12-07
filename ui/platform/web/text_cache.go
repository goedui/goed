//go:build js && wasm

package web

import (
	"strings"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/theme"
)

const (
	textMeasureCap     = 4096
	maxCachedTextBytes = 1024
	maxTextCacheBytes  = 2 << 20
	maxCachedFonts     = 64
	maxCachedRunes     = 2048
)

type textMeasureKey struct {
	text  string
	font  *fontMetrics
	width float32 // Zero disables soft wrapping.
}

type textMeasure struct {
	width    float32
	lines    int
	wrapped  []string
	measured bool
}

type textMeasureCache struct {
	entries map[textMeasureKey]*textMeasure
	order   []textMeasureKey
	next    int
	bytes   int
}

func textCacheCost(key textMeasureKey, value *textMeasure) int {
	return len(key.text) + 16*len(value.wrapped)
}

func (m *textMeasureCache) evict() {
	key := m.order[m.next]
	m.bytes -= textCacheCost(key, m.entries[key])
	delete(m.entries, key)
	m.order[m.next] = textMeasureKey{}
	m.next = (m.next + 1) % textMeasureCap
}

func (m *textMeasureCache) remember(key textMeasureKey, value *textMeasure) {
	if m.entries == nil {
		m.entries = make(map[textMeasureKey]*textMeasure)
		m.order = make([]textMeasureKey, textMeasureCap)
	}
	cost := textCacheCost(key, value)
	for len(m.entries) > 0 && (len(m.entries) >= textMeasureCap || m.bytes+cost > maxTextCacheBytes) {
		m.evict()
	}
	index := (m.next + len(m.entries)) % textMeasureCap
	m.order[index] = key
	m.entries[key] = value
	m.bytes += cost
}

// Measurement and painting share wrapping; cache hits allocate no line strings.
func (c *canvasContext) textLayout(text string, maxW float32, f *fontMetrics) *textMeasure {
	key := textMeasureKey{text: text, font: f, width: maxW}
	cacheable := len(text) <= maxCachedTextBytes
	if cacheable {
		if m, ok := c.textMeasures.entries[key]; ok {
			return m
		}
		// Avoid retaining a whole document through a short substring.
		text = strings.Clone(text)
		key.text = text
	}
	lines := c.wrapLines(text, maxW, f, maxW == 0)
	m := &textMeasure{wrapped: lines, lines: len(lines)}
	if cacheable {
		c.textMeasures.remember(key, m)
	}
	return m
}

func normalizeFont(st renderer.TextStyle) renderer.TextStyle {
	if st.FontFamily == "" {
		st.FontFamily = theme.Default.FontFamily
	}
	if st.FontSize <= 0 {
		st.FontSize = theme.Default.FontSize
	}
	st.FontSize = float32(int(st.FontSize*2+0.5)) / 2
	if st.Weight <= 0 {
		st.Weight = 400
	}
	return st
}
