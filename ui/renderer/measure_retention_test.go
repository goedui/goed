package renderer

import (
	"strings"
	"testing"
)

func TestMeasureCacheDoesNotRetainLongDocuments(t *testing.T) {
	ResetMeasureCache()
	t.Cleanup(ResetMeasureCache)
	ctx := &measureProbe{}
	text := strings.Repeat("long document ", 1024)
	measureTextCached(ctx, text, 300, TextStyle{FontSize: 14})
	if len(measureCache) != 0 {
		t.Fatal("long documents must not be retained by the label cache")
	}
	measureTextCached(ctx, "label", 300, TextStyle{FontSize: 14})
	measureTextCached(ctx, "label", 300, TextStyle{FontSize: 14, LineSpacing: 30})
	if len(measureCache) != 2 {
		t.Fatal("line spacing changes must not reuse old heights")
	}
}
