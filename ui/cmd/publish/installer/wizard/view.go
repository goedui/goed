package wizard

import (
	"fmt"

	"github.com/goedui/goed/ui"
	"github.com/goedui/goed/ui/cmd/publish/internal/bundle"
)

func header(meta bundle.Metadata, preview []byte) *ui.VNode {
	var logo *ui.VNode
	if len(preview) > 0 {
		logo = ui.Image(ui.Props{Data: preview, Style: ui.Style{Width: 22, Height: 22}})
	} else {
		logo = ui.Glyph(ui.Props{Icon: "box", Style: ui.Style{Width: 20, Height: 20, Color: accent}})
	}
	brand := strong(meta.Name, 13, 24)
	brand.Style.MaxWidth = 220
	return ui.HStack(ui.Props{ID: "brand-header", Style: ui.Style{Height: 48, Gap: 10, Align: ui.Center, Background: paper}},
		ui.Box(ui.Props{Style: ui.Style{Width: 10}}),
		logo,
		brand,
		pill("v"+meta.Version, muted, ui.RGB(241, 245, 249)),
		ui.Box(ui.Props{Style: ui.Style{Flex: 1}}),
		ui.WindowCaption(ui.Props{Style: ui.Style{Width: 138, Height: 48}}),
	)
}

func stepConnector(active bool) *ui.VNode {
	color := line
	if active {
		color = accent
	}
	return ui.Box(ui.Props{Style: ui.Style{Width: 44, Height: 2, Radius: 1, Background: color}})
}

func stepStrip(step int) *ui.VNode {
	labels := []string{"选择安装位置", "设置快捷方式", "完成并启动"}
	children := make([]*ui.VNode, 0, len(labels)*2-1)
	for i, label := range labels {
		num := i + 1
		titleColor := muted
		weight := 400
		if num == step {
			titleColor = ink
			weight = 600
		} else if num < step {
			titleColor = accent
			weight = 500
		}
		title := text(label, 12, 24, titleColor)
		title.Style.Weight = weight
		children = append(children, ui.HStack(ui.Props{Style: ui.Style{Height: 28, Gap: 8, Align: ui.Center}},
			stepBadge(num, step),
			title,
		))
		if i < len(labels)-1 {
			children = append(children, stepConnector(num < step))
		}
	}
	return ui.HStack(ui.Props{ID: "step-strip", Style: ui.Style{Height: 58, Padding: 12, Gap: 14, Justify: ui.Center, Align: ui.Center, Background: paper}}, children)
}

func cardHeader(s state) *ui.VNode {
	titles := []string{"安装位置", "快捷方式", "安装完成"}
	subtitles := []string{"选择应用的本地部署目录", "配置桌面与开始菜单快捷入口", "已完成安装，随时可以启动"}
	statusText, statusFg, statusBg := "准备就绪", successText, successBg
	if s.Busy {
		statusText, statusFg, statusBg = "正在处理…", accent, softBlue
	} else if s.Step == 3 {
		statusText, statusFg, statusBg = "安装成功", successText, successBg
	} else if s.Step == 1 && s.DirNonEmpty && s.Options.AllowNonEmpty {
		statusText, statusFg, statusBg = "允许覆盖", accent, softBlue
	} else if s.Step == 1 && s.DirNonEmpty {
		statusText, statusFg, statusBg = "需要确认", warnText, warnBg
	} else if s.Step == 1 && s.DirError != "" {
		statusText, statusFg, statusBg = "需要检查", warnText, warnBg
	}
	return ui.HStack(ui.Props{Style: ui.Style{Height: 60, Padding: 10, Gap: 10, Align: ui.Center}},
		ui.Box(ui.Props{Style: ui.Style{Width: 0}}),
		ui.VStack(ui.Props{Style: ui.Style{Flex: 1, Gap: 2, Justify: ui.Center, Align: ui.Stretch}},
			strong(titles[s.Step-1], 14, 20),
			text(subtitles[s.Step-1], 11, 16, muted),
		),
		pill(statusText, statusFg, statusBg),
		ui.Box(ui.Props{Style: ui.Style{Width: 0}}),
	)
}

func cardFooter(s state, a actions) *ui.VNode {
	var left, right *ui.VNode
	switch s.Step {
	case 1:
		left = ghostButton("cancel", "取消", 72, false, a.Close)
		nextDisabled := s.DirNonEmpty && !s.Options.AllowNonEmpty
		right = primaryButton("next", "下一步  →", 124, nextDisabled, a.Next)
	case 2:
		label := "开始安装  →"
		if s.Busy {
			label = "正在安装…"
		}
		left = secondaryButton("back", "上一步", "", 88, 38, s.Busy, a.Back)
		right = primaryButton("install", label, 134, s.Busy, a.Install)
	default:
		label := "完成并打开  →"
		if s.Busy {
			label = "正在打开…"
		}
		left = ghostButton("close-only", "仅关闭", 76, s.Busy, a.Close)
		right = primaryButton("finish", label, 146, s.Busy, a.Finish)
	}
	return ui.HStack(ui.Props{Style: ui.Style{Height: 64, Padding: 13, Align: ui.Center}},
		ui.Box(ui.Props{Style: ui.Style{Width: 7}}),
		left,
		ui.Box(ui.Props{Style: ui.Style{Flex: 1}}),
		right,
		ui.Box(ui.Props{Style: ui.Style{Width: 7}}),
	)
}

func view(meta bundle.Metadata, preview []byte, s state, a actions) *ui.VNode {
	card := ui.VStack(ui.Props{
		ID: "install-card",
		Style: ui.Style{
			Flex:       1,
			Align:      ui.Stretch,
			Background: paper,
			Border:     line,
			Radius:     18,
		},
		Shadow: &ui.ShadowStyle{Blur: 18, OffsetY: 6, Color: ui.RGBA(15, 23, 42, 22)},
	},
		cardHeader(s),
		ui.Divider(),
		pageBody(meta, s, a),
		ui.Divider(),
		cardFooter(s, a),
	)
	surface := ui.VStack(ui.Props{ID: fmt.Sprintf("page-%d", s.Step), Style: ui.Style{Flex: 1, Align: ui.Stretch}},
		header(meta, preview),
		ui.Divider(),
		ui.HStack(ui.Props{ID: "main-content", Style: ui.Style{Flex: 1, Padding: 26, Gap: 28, Align: ui.Stretch}},
			hero(meta, preview, s.Step),
			card,
		),
		ui.Divider(),
		stepStrip(s.Step),
	)
	return ui.H("layer", ui.Props{Style: ui.Style{Flex: 1}}, gridBackground(), surface)
}
