package main

import (
	"os"

	"github.com/goedui/goed/ui"
	"github.com/goedui/goed/ui/cmd/publish/installer/wizard"
	"github.com/goedui/goed/ui/cmd/publish/internal/bundle"
	"github.com/goedui/goed/ui/cmd/publish/internal/install"
	"github.com/goedui/goed/ui/cmd/publish/internal/winicon"
)

func main() {
	path, err := os.Executable()
	if err != nil {
		showError(err)
		return
	}
	payload, err := bundle.Open(path)
	if err != nil {
		showError(err)
		return
	}
	defer payload.Close()
	icon, err := payload.Icon()
	if err != nil {
		showError(err)
		return
	}
	busy := false
	ui.SetCloseGuard(func() bool { return !busy })
	defer ui.SetCloseGuard(nil)
	root := wizard.New(payload.Meta, winicon.Preview(icon), wizard.Dependencies{
		RequiredBytes: payload.InstalledSize(),
		Busy:          func(value bool) { busy = value },
		Install: func(opts install.Options) (string, error) {
			return install.Run(payload, payload.Meta, opts, install.CreateLinks)
		},
	})
	if err := ui.CreateApp(root).
		Title(payload.Meta.Name+" · 安装向导").
		Size(wizard.WindowWidth, wizard.WindowHeight).
		HiddenTitlebar().
		UseTheme(wizard.Theme()).
		Icon(icon).
		Run(); err != nil {
		showError(err)
	}
}
func showError(err error) {
	root := ui.Component(func(_ *ui.SetupContext) func() *ui.VNode {
		return func() *ui.VNode {
			return ui.VStack(ui.Props{Style: ui.Style{Flex: 1, Padding: 28, Gap: 18}},
				ui.Text(ui.Props{Style: ui.Style{Height: 36, FontSize: 20}}, "无法打开安装包"),
				ui.Text(ui.Props{Style: ui.Style{Flex: 1, FontSize: 13}}, err.Error()),
				ui.Button(ui.Props{OnClick: ui.CloseWindow, Style: ui.Style{Height: 36}}, "关闭"))
		}
	})
	_ = ui.CreateApp(root).Title("安装包错误").Size(500, 260).UseTheme(wizard.Theme()).Run()
}
