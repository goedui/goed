package components

import (
	"reflect"
	"testing"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func TestRadioGroupMouseKeyboardAndDisabledOptions(t *testing.T) {
	t.Cleanup(func() { runtime.SetFocus("") })
	var changes []string
	n := RadioGroup(runtime.Props{ID: "theme-choice", Value: "light", Items: []RadioOption{
		{Value: "light", Label: "Light"}, {Value: "disabled", Disabled: true}, {Value: "dark", Label: "Dark"},
	}, OnChange: func(value string) { changes = append(changes, value) }})
	n.Children[1].OnClick()
	if len(changes) != 0 {
		t.Fatal("disabled choice was selected")
	}
	n.Children[2].OnClick()
	n.Children[2].OnClick()
	if runtime.FocusedID() != n.ID() || !reflect.DeepEqual(changes, []string{"dark"}) {
		t.Fatalf("click did not focus/select exactly once: %v", changes)
	}
	key := n.Attrs["onKeyDown"].(runtime.KeyHandler)
	for _, keyCode := range []int{runtime.KeyRight, runtime.KeyLeft, runtime.KeyHome, runtime.KeyEnd} {
		if !key(runtime.KeyEvent{Key: keyCode, Down: true}) {
			t.Fatalf("key %d was not handled", keyCode)
		}
	}
	if !reflect.DeepEqual(changes, []string{"dark", "light", "dark", "light", "dark"}) {
		t.Fatalf("arrows/Home/End did not skip disabled options: %v", changes)
	}
	selected := 0
	for _, child := range n.Children {
		if child.Props.Selected {
			selected++
		}
	}
	if selected != 1 {
		t.Fatalf("selected choices=%d", selected)
	}
	n.Attrs["disabled"] = true
	n.Children[0].OnClick()
	if key(runtime.KeyEvent{Key: runtime.KeyLeft, Down: true}) || len(changes) != 5 {
		t.Fatal("disabled group accepted input")
	}
}

func TestRadioGroupLayoutColorsAndTabFocus(t *testing.T) {
	selectedBG, selectedFG := runtime.RGB(255, 255, 255), runtime.RGB(0, 120, 212)
	n := RadioGroup(runtime.Props{
		ID: "radio-layout", Value: "Guangzhou", Items: []string{"Beijing", "Shanghai", "Guangzhou", "Shenzhen"},
		Style: runtime.Style{MaxWidth: 350, Height: 32}, SelectedBackground: selectedBG, SelectedColor: selectedFG,
	})
	input := Input(runtime.Props{ID: "radio-before", Value: "test"})
	nodes := paintTabScene(t, VStack(runtime.Props{Style: runtime.Style{Flex: 1}}, input, n))
	runtime.SetFocus(input.ID())
	if !runtime.DispatchKey(nodes, runtime.KeyEvent{Key: runtime.KeyTab, Down: true}) || runtime.FocusedID() != n.ID() {
		t.Fatal("Tab did not reach the radio group")
	}
	for _, width := range []float32{400, 280} {
		ctx := &mockContext{w: width, h: 100}
		renderer.PaintTree(ctx, nodes, theme.Light)
		for _, child := range n.Children {
			if child.H != 26 || child.Y < n.Y || child.Y+child.H > n.Y+n.H || child.X < n.X || child.X+child.W > n.X+n.W+0.01 {
				t.Fatalf("choice escaped group at width %g: child=(%g,%g,%g,%g), group=(%g,%g,%g,%g)", width, child.X, child.Y, child.W, child.H, n.X, n.Y, n.W, n.H)
			}
		}
		foundText, foundBackground := false, false
		selected := n.Children[2]
		for _, draw := range ctx.draws {
			if draw.text == "Guangzhou" && draw.style.Color == renderer.ColorFrom(selectedFG) && draw.style.VAlign == renderer.AlignCenter {
				foundText = true
			}
		}
		for _, rect := range ctx.rounds {
			if rect.x == selected.X && rect.y == selected.Y && rect.c == renderer.ColorFrom(selectedBG) {
				foundBackground = true
			}
		}
		if !foundText || !foundBackground {
			t.Fatal("selected segment did not use its custom background/foreground")
		}
	}
}

func TestRadioGroupEmptyAndUnselectedKeyboard(t *testing.T) {
	t.Cleanup(func() { runtime.SetFocus("") })
	for _, n := range []*runtime.VNode{RadioGroup(), RadioGroup(runtime.Props{ID: "empty-radio"})} {
		runtime.SetFocus(n.ID())
		if n.Attrs["onKeyDown"].(runtime.KeyHandler)(runtime.KeyEvent{Key: runtime.KeyRight, Down: true}) {
			t.Fatal("empty group handled selection")
		}
	}
	value := ""
	n := RadioGroup(runtime.Props{ID: "new-radio", Items: []string{"one", "two"}, OnChange: func(v string) { value = v }})
	runtime.SetFocus(n.ID())
	if !n.Attrs["onKeyDown"].(runtime.KeyHandler)(runtime.KeyEvent{Key: runtime.KeySpace, Down: true}) || value != "one" {
		t.Fatal("Space did not select the first enabled option")
	}
}
