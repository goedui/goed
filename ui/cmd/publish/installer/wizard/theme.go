package wizard

import (
	"fmt"

	"github.com/goedui/goed/ui"
)

const WindowWidth = 860
const WindowHeight = 560

var (
	accent       = ui.RGB(37, 99, 235)
	accentHover  = ui.RGB(29, 78, 216)
	accentPress  = ui.RGB(30, 64, 175)
	accentEnd    = ui.RGB(99, 102, 241)
	softBlue     = ui.RGB(239, 246, 255)
	softIndigo   = ui.RGB(238, 242, 255)
	ink          = ui.RGB(15, 23, 42)
	inkSecondary = ui.RGB(71, 85, 105)
	muted        = ui.RGB(100, 116, 139)
	line         = ui.RGB(226, 232, 240)
	lineSoft     = ui.RGB(238, 242, 247)
	canvasBg     = ui.RGB(247, 249, 252)
	surfaceMuted = ui.RGB(248, 250, 252)
	paper        = ui.RGB(255, 255, 255)
	success      = ui.RGB(16, 185, 129)
	successText  = ui.RGB(5, 150, 105)
	successBg    = ui.RGB(236, 253, 245)
	warnText     = ui.RGB(180, 83, 9)
	warnBg       = ui.RGB(255, 251, 235)
	warnBorder   = ui.RGB(245, 158, 11)
	danger       = ui.RGB(220, 38, 38)
	dangerBg     = ui.RGB(254, 242, 242)
)

func Theme() ui.Theme {
	t := ui.LookupTheme("light")
	t.Name = "publish-light"
	t.Padding = 0
	t.Background = canvasBg
	t.Foreground = ink
	t.Titlebar = paper
	t.TitlebarForeground = muted
	t.TitlebarHover = ui.RGB(241, 245, 249)
	t.Separator = line
	t.Surface = paper
	t.Button = accent
	t.ButtonHover = accentHover
	t.ButtonPressed = accentPress
	t.ButtonForeground = paper
	t.Disabled = ui.RGB(244, 247, 251)
	t.DisabledForeground = ui.RGB(148, 163, 184)
	t.FontFamily = "Microsoft YaHei UI"
	t.FontSize = 13
	return t
}

func text(value string, size, height float32, color ui.Color) *ui.VNode {
	return ui.Text(ui.Props{Style: ui.Style{FontSize: size, Height: height, Color: color, VAlign: ui.Center, Overflow: "hidden"}, Ellipsis: true, Nowrap: true}, value)
}

func strong(value string, size, height float32) *ui.VNode {
	n := text(value, size, height, ink)
	n.Style.Weight = 700
	return n
}

func paragraph(value string, size, height float32, color ui.Color) *ui.VNode {
	return ui.Text(ui.Props{Style: ui.Style{FontSize: size, Height: height, Color: color}}, value)
}

func pill(label string, foreground, background ui.Color) *ui.VNode {
	n := ui.Tag(ui.Props{Label: label, Style: ui.Style{Height: 24, FontSize: 11, Weight: 600, Radius: 12}})
	n.Attrs["fg"] = foreground
	n.Attrs["bg"] = background
	return n
}

func primaryButton(id, label string, width float32, disabled bool, fn func()) *ui.VNode {
	props := ui.Props{
		ID:       id,
		Disabled: disabled,
		OnClick:  fn,
		Style:    ui.Style{Width: width, Height: 38, Radius: 10, Weight: 600, FontSize: 13},
	}
	if !disabled {
		props.Shadow = &ui.ShadowStyle{Blur: 10, OffsetY: 3, Color: ui.RGBA(37, 99, 235, 58)}
	}
	return ui.Button(props, label)
}

func secondaryButton(id, label, icon string, width, height float32, disabled bool, fn func()) *ui.VNode {
	props := ui.Props{
		ID:       id,
		Icon:     icon,
		Variant:  "secondary",
		Disabled: disabled,
		OnClick:  fn,
		Style: ui.Style{
			Width:      width,
			Height:     height,
			Radius:     10,
			Weight:     500,
			FontSize:   13,
			Background: paper,
			Border:     line,
			Color:      ink,
		},
	}
	return ui.Button(props, label)
}

func ghostButton(id, label string, width float32, disabled bool, fn func()) *ui.VNode {
	props := ui.Props{
		ID:       id,
		Variant:  "ghost",
		Disabled: disabled,
		OnClick:  fn,
		Style: ui.Style{
			Width:      width,
			Height:     38,
			Radius:     10,
			Weight:     500,
			FontSize:   13,
			Background: surfaceMuted,
			Border:     lineSoft,
			Color:      inkSecondary,
		},
	}
	return ui.Button(props, label)
}

func linkButton(id, label string, width float32, disabled bool, fn func()) *ui.VNode {
	fg := accent
	if disabled {
		fg = muted
	}
	return ui.Button(ui.Props{
		ID:       id,
		Variant:  "ghost",
		Disabled: disabled,
		OnClick:  fn,
		Style: ui.Style{
			Width:      width,
			Height:     24,
			Padding:    4,
			Radius:     6,
			Weight:     500,
			FontSize:   11,
			Background: paper,
			Color:      fg,
		},
	}, label)
}

// Full-size text alignment keeps every digit centered in its circle at any DPI.
func stepBadge(number, current int) *ui.VNode {
	id := fmt.Sprint(number)
	fg, bg, border := muted, ui.RGB(241, 245, 249), line
	label := id
	switch {
	case number < current:
		fg, bg, border = paper, accent, accent
		label = "✓"
	case number == current:
		fg, bg, border = paper, accent, accent
	}
	return ui.Box(ui.Props{ID: "step-badge-" + id, Style: ui.Style{Width: 26, Height: 26, Radius: 13, Background: bg, Border: border}},
		ui.Text(ui.Props{ID: "step-number-" + id, Style: ui.Style{Width: 26, Height: 26, FontSize: 11, Weight: 700, Color: fg, Align: ui.Center, VAlign: ui.Center}}, label))
}
