package runtime

// TextHighlight decorates a byte range without changing the editor's selection.
// From == To draws a marker for a zero-width match.
type TextHighlight struct {
	From, To   int
	Background Color
}
