//go:build windows

package windows

import "testing"

func TestLegacyTextOptionsExcludeColorFonts(t *testing.T) {
	if options := textDrawOptions(false); options != d2dDrawTextClip {
		t.Fatalf("legacy Direct2D received unsupported flags: %#x", options)
	}
	if options := textDrawOptions(true); options != d2dDrawTextClip|d2dDrawTextEnableColorFont {
		t.Fatalf("modern Direct2D lost color glyphs: %#x", options)
	}
}

func TestRenderFailuresDoNotLoopOnUnsupportedDrawing(t *testing.T) {
	var state renderFailureState
	for i := 0; i < 10; i++ {
		retry, report := state.record(0x80070057) // E_INVALIDARG
		if retry || report != (i == 0) {
			t.Fatalf("permanent failure %d: retry=%t report=%t", i, retry, report)
		}
	}
	state.record(0)
	for i := 0; i < 10; i++ {
		retry, _ := state.record(d2dErrRecreateTarget)
		if retry != (i < 3) {
			t.Fatalf("device recovery %d: retry=%t", i, retry)
		}
	}
	state.record(0)
	if retry, report := state.record(d2dErrRecreateTarget); !retry || !report {
		t.Fatal("successful drawing did not reset recovery")
	}
}
