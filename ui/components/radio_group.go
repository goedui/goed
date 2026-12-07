package components

import (
	"strconv"

	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
	"github.com/goedui/goed/ui/theme"
)

func init() {
	renderer.Register("radio-group", renderer.Widget{
		Measure: measureHStack, Layout: layoutHStack, Paint: paintRadioGroup,
	})
	renderer.Register("radio-option", renderer.Widget{Measure: measureButton, Paint: paintRadioOption})
}

type RadioOption struct {
	Value, Label string
	Disabled     bool
}

// RadioGroup is a segmented single selection. Items accepts []RadioOption or []string.
// Value/OnChange use option values; selected/item colors follow the Tabs props.
func RadioGroup(parts ...any) *runtime.VNode {
	n := runtime.H("radio-group", parts...)
	if n.Attrs == nil {
		n.Attrs = runtime.Attrs{}
	}
	n.Attrs["role"] = "radiogroup"
	if n.Style.Height <= 0 {
		n.Style.Height = 32
	}
	if n.Style.Padding <= 0 {
		n.Style.Padding = 3
	}
	if n.Style.Radius <= 0 {
		n.Style.Radius = 4
	}
	if n.Style.Gap <= 0 {
		n.Style.Gap = 2
	}
	n.Style.Align = runtime.Center
	options := radioOptions(n.Attrs["items"])
	n.Children = nil
	change := func(value string) {
		if !renderer.Enabled(n) || value == renderer.AttrString(n, "value") {
			return
		}
		n.Attrs["value"], n.Props.Value = value, value
		for _, child := range n.Children {
			selected := renderer.AttrString(child, "value") == value
			child.Attrs["selected"], child.Attrs["aria-checked"] = selected, selected
			child.Props.Selected = selected
		}
		if fn := onString(n, "onChange"); fn != nil {
			fn(value)
		}
	}
	for i, option := range options {
		selected := option.Value == renderer.AttrString(n, "value")
		child := runtime.H("radio-option", runtime.Props{
			ID: n.ID() + "-" + strconv.Itoa(i), Label: option.Label, Value: option.Value,
			Selected: selected, Disabled: !renderer.Enabled(n) || option.Disabled,
			Style: runtime.Style{Flex: 1, Height: max(1, n.Style.Height-2*n.Style.Padding),
				Padding: 10, Radius: max(2, n.Style.Radius-1), FontSize: n.Style.FontSize},
		})
		child.Attrs["role"], child.Attrs["aria-checked"] = "radio", selected
		for _, key := range []string{"selectedBackground", "selectedColor", "itemBackground", "itemColor"} {
			child.Attrs[key] = n.Attrs[key]
		}
		if !renderer.ColorSet(n.Props.ItemBackground) {
			child.Attrs["itemBackground"] = n.Style.Background
		}
		if !renderer.ColorSet(n.Props.ItemColor) {
			child.Attrs["itemColor"] = n.Style.Color
		}
		child.OnClick = func() {
			if !renderer.Enabled(n) || !renderer.Enabled(child) {
				return
			}
			runtime.SetFocus(n.ID())
			change(option.Value)
		}
		n.Children = append(n.Children, child)
	}
	n.Attrs["onKeyDown"] = runtime.KeyHandler(func(e runtime.KeyEvent) bool {
		if !e.Down || e.Ctrl || e.Alt || !renderer.Enabled(n) || !runtime.IsFocused(n) {
			return false
		}
		index, step := -1, 1
		for i, option := range options {
			if option.Value == renderer.AttrString(n, "value") {
				index = i
			}
		}
		switch e.Key {
		case runtime.KeyLeft, runtime.KeyUp:
			step = -1
			if index < 0 {
				index = len(options)
			}
		case runtime.KeyRight, runtime.KeyDown:
		case runtime.KeyHome:
			index = -1
		case runtime.KeyEnd:
			index, step = len(options), -1
		case runtime.KeySpace, runtime.KeyEnter:
			if index >= 0 {
				return true
			}
		default:
			return false
		}
		for range options {
			index = (index + step + len(options)) % len(options)
			if !options[index].Disabled {
				change(options[index].Value)
				return true
			}
		}
		return false
	})
	return n
}

func radioOptions(value any) []RadioOption {
	var options []RadioOption
	switch items := value.(type) {
	case []RadioOption:
		options = append(options, items...)
	case []string:
		for _, label := range items {
			options = append(options, RadioOption{Value: label, Label: label})
		}
	}
	for i := range options {
		if options[i].Value == "" {
			options[i].Value = options[i].Label
		}
		if options[i].Label == "" {
			options[i].Label = options[i].Value
		}
	}
	return options
}

func paintRadioGroup(ctx renderer.Context, n *runtime.VNode, style renderer.TextStyle, th theme.Theme) {
	copy := *n
	if !renderer.ColorSet(copy.Style.Background) {
		copy.Style.Background = th.Titlebar
	}
	paintHStack(ctx, &copy, style, th)
	if renderer.Enabled(n) && runtime.IsFocused(n) {
		renderer.StrokeRounded(ctx, n.X, n.Y, n.W, n.H, n.Style.Radius, 1, renderer.ColorFrom(th.Button))
	}
}

func paintRadioOption(ctx renderer.Context, n *runtime.VNode, style renderer.TextStyle, th theme.Theme) {
	bg, fg := th.Titlebar, th.Foreground
	bgKey, fgKey := "itemBackground", "itemColor"
	if renderer.AttrBool(n, "selected") {
		bg, fg = th.Background, th.Button
		bgKey, fgKey = "selectedBackground", "selectedColor"
	}
	if color, ok := attrColor(n, bgKey); ok && renderer.ColorSet(color) {
		bg = color
	}
	if color, ok := attrColor(n, fgKey); ok && renderer.ColorSet(color) {
		fg = color
	}
	if !renderer.Enabled(n) {
		bg, fg = th.DisabledColors()
	} else if renderer.PointerIn(n.X, n.Y, n.W, n.H) && !renderer.AttrBool(n, "selected") {
		bg = runtime.Color(nudgeBackground(renderer.ColorFrom(bg), renderer.PointerDown()))
	}
	ctx.FillRoundedRect(n.X, n.Y, n.W, n.H, n.Style.Radius, renderer.ColorFrom(bg))
	ctx.DrawText(buttonLabel(n), n.X+4, n.Y, max(0, n.W-8), n.H, renderer.TextStyle{
		FontFamily: style.FontFamily, FontSize: style.FontSize, Weight: 400,
		Color: renderer.ColorFrom(fg), Align: renderer.AlignCenter, VAlign: renderer.AlignCenter, NoWrap: true,
	})
}
