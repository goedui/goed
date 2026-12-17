package wizard

import (
	"fmt"

	"github.com/goedui/goed/ui"
	"github.com/goedui/goed/ui/cmd/publish/internal/bundle"
	"github.com/goedui/goed/ui/renderer"
)

func storageBar(s state) *ui.VNode {
	return ui.Canvas(ui.Props{ID: "storage-bar", Style: ui.Style{Height: 6}, OnPaint: func(ctx ui.PaintContext, x, y, w, h float32) {
		radius := h / 2
		ctx.FillRoundedRect(x, y, w, h, radius, renderer.ColorFrom(line))
		if !s.HasDiskInfo || s.TotalBytes == 0 {
			return
		}
		used := float64(0)
		if s.TotalBytes > s.FreeBytes {
			used = float64(s.TotalBytes-s.FreeBytes) / float64(s.TotalBytes)
		}
		if used < 0.04 {
			used = 0.04
		}
		if used > 1 {
			used = 1
		}
		barColor := accent
		if s.RequiredBytes > 0 && s.FreeBytes < s.RequiredBytes {
			barColor = danger
		} else if used > 0.90 {
			barColor = warnText
		}
		fillW := w * float32(used)
		if fillW < h {
			fillW = h
		}
		ctx.FillRoundedRect(x, y, fillW, h, radius, renderer.ColorFrom(barColor))
	}})
}

func locationInfoPanel(s state) *ui.VNode {
	reqLabel := "轻量本地部署"
	if s.RequiredBytes > 0 {
		reqLabel = "所需空间  " + formatBytes(s.RequiredBytes)
	}
	freeLabel := "目标目录空间就绪"
	freeColor := muted
	if s.HasDiskInfo {
		freeLabel = fmt.Sprintf("%s 可用  %s", volumeLabel(s.Options.Directory), formatBytes(s.FreeBytes))
		if s.RequiredBytes > 0 && s.FreeBytes < s.RequiredBytes {
			freeColor = danger
		}
	}

	dirIcon := "check"
	dirColor := successText
	dirTip := "目录有效 · 文件将直接安装至此目录，不覆盖已有文件"
	switch {
	case s.DirNonEmpty && s.Options.AllowNonEmpty:
		dirIcon = "check"
		dirColor = accent
		dirTip = "已允许在非空目录安装 · 仅覆盖同名文件，其余已有文件保留"
	case s.DirNonEmpty:
		dirIcon = "problems"
		dirColor = warnText
		dirTip = "该目录已有文件 · 请先勾选下方醒目同意项以继续安装"
	case s.DirError != "":
		dirIcon = "problems"
		dirColor = warnText
		dirTip = s.DirError
	}

	return ui.VStack(ui.Props{
		ID: "location-info",
		Style: ui.Style{
			Height:     74,
			Padding:    9,
			Gap:        5,
			Radius:     12,
			Background: surfaceMuted,
			Border:     lineSoft,
			Align:      ui.Stretch,
		},
	},
		ui.HStack(ui.Props{Style: ui.Style{Height: 16, Align: ui.Center}},
			text(reqLabel, 11, 16, inkSecondary),
			ui.Box(ui.Props{Style: ui.Style{Flex: 1}}),
			text(freeLabel, 11, 16, freeColor),
		),
		storageBar(s),
		ui.HStack(ui.Props{Style: ui.Style{Height: 22, Gap: 7, Align: ui.Center}},
			ui.Glyph(ui.Props{Icon: dirIcon, Style: ui.Style{Width: 14, Height: 14, Color: dirColor}}),
			text(dirTip, 11, 20, dirColor),
		),
	)
}

const overwriteConsentCopy = "我同意在已有文件的目录中安装，知道存在覆盖同名文件的可能性，允许本次安装继续进行。"

func overwriteConsentCard(s state, a actions) *ui.VNode {
	checked := s.Options.AllowNonEmpty
	bg, border, fg := warnBg, warnBorder, warnText
	if checked {
		bg, border, fg = softBlue, accent, ink
	}
	return ui.HStack(ui.Props{
		ID: "allow-non-empty-card",
		OnClick: func() {
			if !s.Busy && a.AllowNonEmpty != nil {
				a.AllowNonEmpty(!checked)
			}
		},
		Style: ui.Style{
			Height:     52,
			Padding:    8,
			Gap:        9,
			Radius:     10,
			Background: bg,
			Border:     border,
			Align:      ui.Center,
		},
	},
		ui.Checkbox(ui.Props{
			ID:       "allow-non-empty",
			Value:    checked,
			Disabled: s.Busy,
			OnChange: a.AllowNonEmpty,
			Style:    ui.Style{Width: 16, Height: 20},
		}),
		ui.Text(ui.Props{
			ID: "allow-non-empty-text",
			Style: ui.Style{
				Flex:     1,
				Height:   34,
				FontSize: 11.5,
				Weight:   600,
				Color:    fg,
				VAlign:   ui.Center,
			},
		}, overwriteConsentCopy),
	)
}

func shortcutRow(id, label, hint string, checked, disabled bool, onChange func(bool)) *ui.VNode {
	return ui.HStack(ui.Props{Style: ui.Style{Height: 38, Padding: 8, Gap: 8, Align: ui.Center}},
		ui.Checkbox(ui.Props{
			ID:       id,
			Label:    label,
			Value:    checked,
			Disabled: disabled,
			OnChange: onChange,
			Style:    ui.Style{Flex: 1, Height: 22, FontSize: 13},
		}),
		text(hint, 11, 20, muted),
	)
}

func summaryRow(label, value string) *ui.VNode {
	lbl := text(label, 11, 22, muted)
	lbl.Style.Width = 70
	val := text(value, 12, 22, ink)
	val.Style.Flex = 1
	return ui.HStack(ui.Props{Style: ui.Style{Height: 26, Gap: 10, Align: ui.Center}}, lbl, val)
}

func pageBody(meta bundle.Metadata, s state, a actions) *ui.VNode {
	var fields []*ui.VNode
	switch s.Step {
	case 1:
		isDefault := s.Options.Directory == s.DefaultDirectory
		fields = []*ui.VNode{
			ui.HStack(ui.Props{Style: ui.Style{Height: 24, Align: ui.Center}},
				strong("目标文件夹", 13, 22),
				ui.Box(ui.Props{Style: ui.Style{Flex: 1}}),
				linkButton("reset-path", "恢复默认", 68, isDefault || s.Busy, a.ResetPath),
			),
			ui.HStack(ui.Props{Style: ui.Style{Height: 40, Gap: 8, Align: ui.Center}},
				ui.Input(ui.Props{
					ID:       "install-path",
					Value:    s.Options.Directory,
					OnInput:  a.Path,
					OnSubmit: func(string) { a.Next() },
					Style:    ui.Style{Flex: 1, Height: 40, FontSize: 12, Radius: 10, Background: paper},
				}),
				secondaryButton("browse", "浏览…", "folder", 92, 40, s.Busy, a.Browse),
			),
			locationInfoPanel(s),
		}
		if s.DirNonEmpty {
			fields = append(fields, overwriteConsentCard(s, a))
		}
	case 2:
		group := ui.VStack(ui.Props{
			Style: ui.Style{
				Height:     77,
				Radius:     12,
				Background: surfaceMuted,
				Border:     lineSoft,
				Align:      ui.Stretch,
			},
		},
			shortcutRow("desktop", "创建桌面快捷方式", "便于一键启动", s.Options.Desktop, s.Busy, a.Desktop),
			ui.Divider(),
			shortcutRow("start-menu", "创建开始菜单快捷方式", "支持系统搜索", s.Options.StartMenu, s.Busy, a.StartMenu),
		)
		fields = []*ui.VNode{
			group,
			strong("快捷方式名称", 12, 20),
			ui.Input(ui.Props{
				ID:       "shortcut-name",
				Value:    s.Options.ShortcutName,
				OnInput:  a.Name,
				Disabled: s.Busy || (!s.Options.Desktop && !s.Options.StartMenu),
				Style:    ui.Style{Height: 38, FontSize: 13, Radius: 10, Background: paper},
			}),
			text("自动复用应用图标；取消上方两项可跳过快捷方式创建。", 11, 18, muted),
		}
	default:
		summary := ui.VStack(ui.Props{
			ID: "install-summary",
			Style: ui.Style{
				Height:     112,
				Padding:    12,
				Gap:        4,
				Radius:     12,
				Background: surfaceMuted,
				Border:     lineSoft,
				Align:      ui.Stretch,
			},
		},
			summaryRow("安装位置", s.Options.Directory),
			summaryRow("快捷方式", shortcutSummary(s.Options)),
			summaryRow("版本信息", fmt.Sprintf("v%s  ·  %s", meta.Version, meta.Publisher)),
		)
		fields = []*ui.VNode{
			ui.HStack(ui.Props{Style: ui.Style{Height: 52, Gap: 12, Align: ui.Center}},
				ui.Box(ui.Props{Style: ui.Style{Width: 46, Height: 46, Padding: 10, Radius: 14, Background: successBg}},
					ui.Glyph(ui.Props{Icon: "check", Style: ui.Style{Width: 26, Height: 26, Color: success}})),
				ui.VStack(ui.Props{Style: ui.Style{Flex: 1, Gap: 2, Justify: ui.Center, Align: ui.Stretch}},
					strong("安装已完成", 17, 26),
					text("应用已部署完毕，随时可以启动使用。", 11, 18, muted),
				),
			),
			ui.Box(ui.Props{Style: ui.Style{Height: 4}}),
			summary,
		}
	}

	message := s.Error
	color := danger
	if s.Busy {
		message = "正在处理，请稍候…"
		color = accent
	}
	if s.Step == 1 && s.DirNonEmpty {
		if message != "" {
			fields = append(fields,
				ui.Text(ui.Props{ID: "status", Style: ui.Style{Height: 16, FontSize: 11, Color: color, VAlign: ui.Center, Overflow: "hidden"}}, message),
			)
		} else {
			fields = append(fields, ui.Box(ui.Props{Style: ui.Style{Flex: 1}}))
		}
		return ui.VStack(ui.Props{ID: "page-body", Style: ui.Style{Flex: 1, Padding: 16, Gap: 7, Align: ui.Stretch}}, fields)
	}
	fields = append(fields,
		ui.Box(ui.Props{Style: ui.Style{Flex: 1}}),
		ui.Text(ui.Props{ID: "status", Style: ui.Style{Height: 24, FontSize: 11, Color: color, VAlign: ui.Center, Overflow: "hidden"}}, message),
	)
	return ui.VStack(ui.Props{ID: "page-body", Style: ui.Style{Flex: 1, Padding: 18, Gap: 8, Align: ui.Stretch}}, fields)
}
