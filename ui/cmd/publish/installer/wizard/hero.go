package wizard

import (
	"math"

	"github.com/goedui/goed/ui"
	"github.com/goedui/goed/ui/cmd/publish/internal/bundle"
	"github.com/goedui/goed/ui/renderer"
)

func gridBackground() *ui.VNode {
	return ui.Canvas(ui.Props{ID: "background-grid", Style: ui.Style{Flex: 1}, OnPaint: func(ctx ui.PaintContext, x, y, w, h float32) {
		ctx.FillRect(x, y, w, h, renderer.ColorFrom(canvasBg))
		// Subtle radial ambient glow anchored behind the brand hero on the left.
		renderer.FillRadialGradient(ctx, renderer.RadialGradient{
			X: x, Y: y, W: w, H: h,
			CenterX: x + w*0.18, CenterY: y + h*0.24,
			Spread: w * 0.56,
			From:   renderer.RGBA(59, 130, 246, 26),
			To:     renderer.RGBA(59, 130, 246, 0),
		})
		renderer.FillRadialGradient(ctx, renderer.RadialGradient{
			X: x, Y: y, W: w, H: h,
			CenterX: x + w*0.26, CenterY: y + h*0.76,
			Spread: w * 0.46,
			From:   renderer.RGBA(99, 102, 241, 20),
			To:     renderer.RGBA(99, 102, 241, 0),
		})
		// Soft, radially attenuated micro-grid that fades gracefully toward the bottom-right.
		step := float32(36)
		cx, cy := x+w*0.22, y+h*0.36
		maxDist := float32(math.Hypot(float64(w*0.85), float64(h*0.85)))
		if maxDist <= 0 {
			maxDist = 1
		}
		for row := float32(0); row < h; row += step {
			bottom := row + step
			if bottom > h {
				bottom = h
			}
			for col := float32(0); col < w; col += step {
				right := col + step
				if right > w {
					right = w
				}
				dist := float32(math.Hypot(float64(x+col-cx), float64(y+row-cy)))
				fade := 1 - dist/maxDist
				if fade <= 0.05 {
					continue
				}
				alpha := uint8(fade * fade * 26)
				if alpha == 0 {
					continue
				}
				color := renderer.RGBA(100, 116, 139, alpha)
				ctx.DrawLine(x+col, y+row, x+right, y+row, color, 0.5)
				ctx.DrawLine(x+col, y+row, x+col, y+bottom, color, 0.5)
			}
		}
	}})
}

func gradientTitle(value string) *ui.VNode {
	return ui.Canvas(ui.Props{ID: "hero-accent", Style: ui.Style{Height: 46}, OnPaint: func(ctx ui.PaintContext, x, y, w, h float32) {
		style := ui.PaintTextStyle{FontFamily: "Microsoft YaHei UI", FontSize: 30, Weight: 700, NoWrap: true}
		tw, th := ctx.MeasureText(value, 10000, style)
		if tw > w && tw > 0 {
			style.FontSize *= w / tw
			_, th = ctx.MeasureText(value, 10000, style)
		}
		ctx.PushClip(x, y, w, h)
		defer ctx.PopClip()
		chars := []rune(value)
		cx := x
		for i, ch := range chars {
			factor := float32(i) / float32(max(1, len(chars)-1))
			// Smooth royal-blue (#2563EB) to indigo-violet (#6366F1) gradient.
			r := uint8(37 + factor*62)
			g := uint8(99 + factor*3)
			b := uint8(235 + factor*6)
			style.Color = ui.PaintColor(ui.RGB(r, g, b))
			cw, _ := ctx.MeasureText(string(ch), 10000, style)
			ctx.DrawText(string(ch), cx, y+(h-th)/2, cw+2, h, style)
			cx += cw
		}
	}})
}

func heroLogo(preview []byte) *ui.VNode {
	var icon *ui.VNode
	if len(preview) > 0 {
		icon = ui.Image(ui.Props{Data: preview, Style: ui.Style{Width: 38, Height: 38}})
	} else {
		icon = ui.Glyph(ui.Props{Icon: "box", Style: ui.Style{Width: 30, Height: 30, Color: accent}})
	}
	return ui.Box(ui.Props{
		ID: "hero-logo",
		Style: ui.Style{
			Width:      54,
			Height:     54,
			Padding:    8,
			Radius:     14,
			Background: paper,
			Border:     line,
		},
		Shadow: &ui.ShadowStyle{Blur: 12, OffsetY: 4, Color: ui.RGBA(15, 23, 42, 20)},
	}, icon)
}

func hero(meta bundle.Metadata, preview []byte, step int) *ui.VNode {
	first, second, highlight := "全新体验", "即刻开启", meta.Name
	desc := "自主选择安装位置与入口方式，\n几步完成配置，随时投入使用。"
	badge := "安装引导"
	if step == 2 {
		first, second, highlight = "随心定制", "一键直达", "按你的习惯配置"
		desc = "自由决定桌面与开始菜单入口，\n让常用工具触手可及。"
		badge = "快捷方式"
	}
	if step == 3 {
		first, second, highlight = "一切就绪", "即刻出发", "欢迎使用 " + meta.Name
		desc = "所有文件与配置均已部署完成，\n点击下方按钮即可启动应用。"
		badge = "部署完成"
	}
	return ui.VStack(ui.Props{ID: "hero", Style: ui.Style{Width: 292, Gap: 4, Justify: ui.Center, Align: ui.Stretch}},
		ui.HStack(ui.Props{Style: ui.Style{Height: 54, Gap: 12, Align: ui.Center}},
			heroLogo(preview),
			ui.VStack(ui.Props{Style: ui.Style{Flex: 1, Gap: 4, Justify: ui.Center, Align: ui.Start}},
				pill(badge, accent, softBlue),
				text("由 "+meta.Publisher+" 发布", 11, 18, muted),
			),
		),
		ui.Box(ui.Props{Style: ui.Style{Height: 16}}),
		strong(first, 34, 42),
		strong(second, 34, 42),
		gradientTitle(highlight),
		ui.Box(ui.Props{Style: ui.Style{Height: 10}}),
		paragraph(desc, 13, 44, inkSecondary),
		ui.Box(ui.Props{Style: ui.Style{Height: 14}}),
		ui.HStack(ui.Props{Style: ui.Style{Height: 26, Gap: 7, Align: ui.Center}},
			ui.Glyph(ui.Props{Icon: "shield", Style: ui.Style{Width: 15, Height: 15, Color: accent}}),
			text("本地离线安装  ·  无需管理员权限", 11, 22, muted),
		),
	)
}
