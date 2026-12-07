package components

import (
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func paintTabScene(t *testing.T, root *runtime.VNode) []*runtime.VNode {
	t.Helper()
	runtime.SetFocus("")
	t.Cleanup(func() {
		runtime.SetFocus("")
		runtime.Walk([]*runtime.VNode{root}, func(n *runtime.VNode) bool {
			ResetInputState(n.ID())
			runtime.SetBlurHook(n.ID(), nil)
			return false
		})
	})
	nodes := []*runtime.VNode{root}
	renderer.PaintTree(&mockContext{w: 800, h: 600}, nodes, theme.Light)
	return nodes
}

func TestTabMovesInputFocusAndCommitsBlur(t *testing.T) {
	blurs, edits := 0, 0
	account := Input(runtime.Props{ID: "tab-account", Value: "name", OnBlur: func() { blurs++ }})
	password := Input(runtime.Props{ID: "tab-password", Password: true, OnInput: func(string) { edits++ }})
	readonly := Input(runtime.Props{ID: "tab-readonly", Value: "readonly", Readonly: true})
	unlaid := Input(runtime.Props{ID: "tab-unlaid"})
	nodes := paintTabScene(t, VStack(runtime.Props{Style: runtime.Style{Flex: 1}},
		account, Input(runtime.Props{ID: "tab-disabled", Disabled: true}), Input(), unlaid,
		Button(runtime.Props{ID: "tab-button"}, "Action"), password, readonly))
	unlaid.W, unlaid.H = 0, 0
	runtime.SetFocus(account.ID())
	steps := []struct {
		shift bool
		want  string
	}{
		{false, password.ID()}, {false, readonly.ID()}, {false, account.ID()},
		{true, readonly.ID()}, {true, password.ID()}, {true, account.ID()},
	}
	for _, step := range steps {
		if !runtime.DispatchKey(nodes, runtime.KeyEvent{Key: runtime.KeyTab, Down: true, Shift: step.shift}) {
			t.Fatal("Tab was not handled")
		}
		if got := runtime.FocusedID(); got != step.want {
			t.Fatalf("Shift=%v: focus=%q, want %q", step.shift, got, step.want)
		}
	}
	if blurs != 2 || edits != 0 {
		t.Fatalf("Tab should commit blur without editing: blurs=%d edits=%d", blurs, edits)
	}
}

func TestTabStartsAtAnEdgeAndIgnoresModifiersAndCharacterEcho(t *testing.T) {
	nodes := paintTabScene(t, VStack(runtime.Props{Style: runtime.Style{Flex: 1}},
		Input(runtime.Props{ID: "tab-first"}), Input(runtime.Props{ID: "tab-last"})))
	for _, tc := range []struct {
		shift bool
		want  string
	}{{false, "tab-first"}, {true, "tab-last"}} {
		runtime.SetFocus("")
		runtime.DispatchKey(nodes, runtime.KeyEvent{Key: runtime.KeyTab, Down: true, Shift: tc.shift})
		if runtime.FocusedID() != tc.want {
			t.Fatalf("empty focus: got %q, want %q", runtime.FocusedID(), tc.want)
		}
	}
	runtime.SetFocus("tab-first")
	for _, event := range []runtime.KeyEvent{
		{Key: runtime.KeyTab, Down: true, Ctrl: true},
		{Key: runtime.KeyTab, Down: true, Alt: true},
		{Key: runtime.KeyTab},
		{Char: '\t', Down: true},
	} {
		runtime.DispatchKey(nodes, event)
		if runtime.FocusedID() != "tab-first" {
			t.Fatalf("unexpected navigation for %+v", event)
		}
	}
}

func TestTabStaysInTopDialogAndDoesNotEditItsBackdrop(t *testing.T) {
	var backgroundEdits int
	background := Textarea(runtime.Props{ID: "tab-background", Value: "unchanged", OnInput: func(string) { backgroundEdits++ }})
	first := Dialog(runtime.Props{}, Input(runtime.Props{ID: "tab-lower-dialog"}))
	second := Dialog(runtime.Props{}, VStack(runtime.Props{},
		Input(runtime.Props{ID: "tab-dialog-account"}), Input(runtime.Props{ID: "tab-dialog-password", Password: true})))
	nodes := paintTabScene(t, runtime.H("layer", runtime.Props{Style: runtime.Style{Flex: 1}},
		background, first, second))
	runtime.SetFocus(background.ID())
	for _, want := range []string{"tab-dialog-account", "tab-dialog-password", "tab-dialog-account"} {
		runtime.DispatchKey(nodes, runtime.KeyEvent{Key: runtime.KeyTab, Down: true})
		if got := runtime.FocusedID(); got != want {
			t.Fatalf("dialog focus=%q, want %q", got, want)
		}
	}
	runtime.DispatchKey(nodes, runtime.KeyEvent{Key: runtime.KeyTab, Down: true, Shift: true})
	if runtime.FocusedID() != "tab-dialog-password" || backgroundEdits != 0 {
		t.Fatal("Tab escaped the dialog or edited the background textarea")
	}
}

func TestTabDoesNotReachBackgroundThroughEmptyDialog(t *testing.T) {
	nodes := paintTabScene(t, runtime.H("layer", runtime.Props{Style: runtime.Style{Flex: 1}},
		Input(runtime.Props{ID: "tab-behind-empty-dialog"}), Dialog()))
	if !runtime.DispatchKey(nodes, runtime.KeyEvent{Key: runtime.KeyTab, Down: true}) || runtime.FocusedID() != "" {
		t.Fatal("an empty modal should consume Tab without focusing its backdrop")
	}
}

func TestTabKeepsCustomHandlersAndMultilineIndent(t *testing.T) {
	var intercepted, edits int
	custom := Input(runtime.Props{ID: "tab-custom", OnKeyDown: func(e runtime.KeyEvent) bool {
		if e.Key == runtime.KeyTab {
			intercepted++
			return true
		}
		return false
	}})
	area := Textarea(runtime.Props{ID: "tab-editor", OnInput: func(v string) {
		edits++
		if v != "\t" {
			t.Errorf("indent=%q, want one tab", v)
		}
	}})
	nodes := paintTabScene(t, VStack(runtime.Props{Style: runtime.Style{Flex: 1}},
		custom, area, Input(runtime.Props{ID: "tab-after-editor"})))
	runtime.SetFocus(custom.ID())
	runtime.DispatchKey(nodes, runtime.KeyEvent{Key: runtime.KeyTab, Down: true})
	if intercepted != 1 || runtime.FocusedID() != custom.ID() {
		t.Fatal("Tab should honor a custom field handler exactly once")
	}
	runtime.SetFocus(area.ID())
	runtime.DispatchKey(nodes, runtime.KeyEvent{Key: runtime.KeyTab, Down: true})
	if edits != 1 || runtime.FocusedID() != area.ID() {
		t.Fatal("editable multiline fields should keep Tab indentation")
	}
}
