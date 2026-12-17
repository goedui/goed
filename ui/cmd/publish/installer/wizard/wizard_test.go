package wizard

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goedui/goed/ui"
	"github.com/goedui/goed/ui/cmd/publish/internal/bundle"
	"github.com/goedui/goed/ui/cmd/publish/internal/install"
	"github.com/goedui/goed/ui/renderer"
	"github.com/goedui/goed/ui/runtime"
)

func fixture(t *testing.T, deps Dependencies) func() []*ui.VNode {
	t.Helper()
	if deps.Directory == "" {
		deps.Directory = filepath.Join(t.TempDir(), "app")
	}
	if deps.Async == nil {
		deps.Async = func(fn func()) { fn() }
	}
	if deps.Post == nil {
		deps.Post = func(fn func()) { fn() }
	}
	app := New(bundle.Metadata{Name: "测试应用", Version: "1.0", Publisher: "goed", Executable: "app.exe"}, nil, deps)
	inst := runtime.Mount(app, nil)
	t.Cleanup(inst.Unmount)
	return func() []*ui.VNode {
		nodes := inst.Render()
		renderer.PaintTree(&paintContext{}, nodes, Theme())
		return nodes
	}
}
func node(t *testing.T, nodes []*ui.VNode, id string) *ui.VNode {
	t.Helper()
	var found *ui.VNode
	runtime.Walk(nodes, func(n *ui.VNode) bool {
		if n.ID() == id {
			found = n
			return true
		}
		return false
	})
	if found == nil {
		t.Fatalf("missing node %s", id)
	}
	return found
}
func click(t *testing.T, render func() []*ui.VNode, id string) {
	t.Helper()
	n := node(t, render(), id)
	hit := runtime.HitNode(render(), n.X+n.W/2, n.Y+n.H/2)
	if hit == nil || hit.ID() != id {
		t.Fatalf("%s not hittable at %.0f,%.0f: %+v", id, n.X+n.W/2, n.Y+n.H/2, hit)
	}
	n.OnClick()
}
func TestThreePagesAndLaunch(t *testing.T) {
	closed, launched := false, false
	calls := 0
	render := fixture(t, Dependencies{
		Install: func(opts install.Options) (string, error) {
			calls++
			if opts.ShortcutName != "测试应用" || !opts.Desktop || !opts.StartMenu {
				t.Fatal(opts)
			}
			return filepath.Join(opts.Directory, "app.exe"), nil
		},
		Launch: func(exe string) error { launched = strings.HasSuffix(exe, "app.exe"); return nil }, Close: func() { closed = true },
	})
	node(t, render(), "page-1")
	click(t, render, "next")
	node(t, render(), "page-2")
	if node(t, render(), "shortcut-name").Props.Value != "测试应用" {
		t.Fatal("missing default name")
	}
	click(t, render, "install")
	node(t, render(), "page-3")
	if calls != 1 || launched {
		t.Fatal("application must not launch until finish")
	}
	click(t, render, "finish")
	if !closed || !launched {
		t.Fatal("finish did not launch and close")
	}
}
func TestValidationBrowseAndBack(t *testing.T) {
	target := filepath.Join(t.TempDir(), "选定目录")
	render := fixture(t, Dependencies{Browse: func() (string, bool, error) { return target, true, nil }})
	node(t, render(), "install-path").Props.OnInput("relative")
	click(t, render, "next")
	node(t, render(), "page-1")
	if node(t, render(), "status").Text == "" {
		t.Fatal("no validation error")
	}
	click(t, render, "browse")
	if node(t, render(), "install-path").Props.Value != target {
		t.Fatal("browse ignored")
	}
	click(t, render, "next")
	click(t, render, "back")
	node(t, render(), "page-1")
}
func TestFailuresStayVisibleAndCanRetry(t *testing.T) {
	installFailed, launchFailed := true, true
	closed := false
	render := fixture(t, Dependencies{Install: func(install.Options) (string, error) {
		if installFailed {
			return "", errors.New("安装错误")
		}
		return "app.exe", nil
	}, Launch: func(string) error {
		if launchFailed {
			return errors.New("启动错误")
		}
		return nil
	}, Close: func() { closed = true }})
	click(t, render, "next")
	click(t, render, "install")
	node(t, render(), "page-2")
	if node(t, render(), "status").Text != "安装错误" {
		t.Fatal("hidden install failure")
	}
	installFailed = false
	click(t, render, "install")
	click(t, render, "finish")
	node(t, render(), "page-3")
	if closed || node(t, render(), "status").Text != "启动错误" {
		t.Fatal("hidden launch failure")
	}
	launchFailed = false
	click(t, render, "finish")
	if !closed {
		t.Fatal("retry did not close")
	}
}
func TestBusyAndShortcutToggles(t *testing.T) {
	var pending func()
	var got install.Options
	busy := false
	render := fixture(t, Dependencies{Async: func(fn func()) { pending = fn }, Install: func(opts install.Options) (string, error) { got = opts; return "app.exe", nil }, Busy: func(v bool) { busy = v }})
	click(t, render, "next")
	node(t, render(), "desktop").Props.OnChange.(func(bool))(false)
	node(t, render(), "start-menu").Props.OnChange.(func(bool))(false)
	node(t, render(), "shortcut-name").Props.OnInput("invalid/name")
	click(t, render, "install")
	if !busy || !node(t, render(), "install").Props.Disabled || !node(t, render(), "back").Props.Disabled {
		t.Fatal("busy controls are enabled")
	}
	pending()
	if busy || got.Desktop || got.StartMenu {
		t.Fatal("shortcut flags ignored")
	}
	node(t, render(), "page-3")
}
func TestResetPathAndCloseOnly(t *testing.T) {
	closed := false
	defaultDir := filepath.Join(t.TempDir(), "default-app")
	customDir := filepath.Join(t.TempDir(), "custom-app")
	render := fixture(t, Dependencies{
		Directory:     defaultDir,
		RequiredBytes: 10 << 20,
		DiskSpace:     func(string) (uint64, uint64, bool) { return 50 << 30, 100 << 30, true },
		Install:       func(install.Options) (string, error) { return "app.exe", nil },
		Close:         func() { closed = true },
	})
	if !node(t, render(), "reset-path").Props.Disabled {
		t.Fatal("reset-path should be disabled when directory equals default")
	}
	node(t, render(), "install-path").Props.OnInput(customDir)
	if node(t, render(), "reset-path").Props.Disabled {
		t.Fatal("reset-path should be enabled after custom path input")
	}
	click(t, render, "reset-path")
	if node(t, render(), "install-path").Props.Value != defaultDir {
		t.Fatal("reset-path did not restore default directory")
	}
	click(t, render, "next")
	click(t, render, "install")
	node(t, render(), "install-summary")
	click(t, render, "close-only")
	if !closed {
		t.Fatal("close-only did not close window")
	}
}
func TestNonEmptyDirectoryRequiresConsentCheckbox(t *testing.T) {
	dir1 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir1, "existing.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir2, "other.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}

	var gotOpts install.Options
	render := fixture(t, Dependencies{
		Directory: dir1,
		Install: func(opts install.Options) (string, error) {
			gotOpts = opts
			return filepath.Join(opts.Directory, "app.exe"), nil
		},
	})

	nodes := render()
	if consent := node(t, nodes, "allow-non-empty"); consent.Props.Value != false {
		t.Fatal("非空目录勾选框默认不应勾选")
	}
	if textNode := node(t, nodes, "allow-non-empty-text"); textNode.Text != overwriteConsentCopy {
		t.Fatalf("醒目标语不匹配: %q", textNode.Text)
	}
	if !node(t, nodes, "next").Props.Disabled {
		t.Fatal("未勾选同意项时，下一步按钮必须禁用")
	}
	// 即使通过回车触发 OnSubmit 也不应进入第二步。
	node(t, nodes, "install-path").Props.OnSubmit(dir1)
	node(t, render(), "page-1")

	// 检查包含醒目卡片时所有控件仍在窗口范围内。
	runtime.Walk(render(), func(n *ui.VNode) bool {
		if n.Y < 0 || n.Y+n.H > WindowHeight+0.1 || n.X < 0 || n.X+n.W > WindowWidth+0.1 {
			t.Errorf("non-empty page out of bounds %s/%s: %.0f %.0f %.0f %.0f", n.ID(), n.Tag, n.X, n.Y, n.W, n.H)
		}
		return false
	})

	// 勾选同意后，下一步解锁并能继续完成安装。
	click(t, render, "allow-non-empty")
	if node(t, render(), "next").Props.Disabled {
		t.Fatal("勾选同意后应允许进入下一步")
	}

	// 切换到另一个非空目录时，勾选状态应自动重置回未勾选。
	node(t, render(), "install-path").Props.OnInput(dir2)
	if node(t, render(), "allow-non-empty").Props.Value != false || !node(t, render(), "next").Props.Disabled {
		t.Fatal("更换目标目录后应重置覆盖勾选状态并重新拦截")
	}

	// 重新勾选并完成安装，验证 AllowNonEmpty 透传到 install.Options。
	click(t, render, "allow-non-empty")
	click(t, render, "next")
	node(t, render(), "page-2")
	click(t, render, "install")
	node(t, render(), "page-3")
	if !gotOpts.AllowNonEmpty || gotOpts.Directory != dir2 {
		t.Fatalf("安装参数未透传 AllowNonEmpty: %+v", gotOpts)
	}
}
func TestLayout(t *testing.T) {
	render := fixture(t, Dependencies{Install: func(install.Options) (string, error) { return "app.exe", nil }})
	for page, id := range []string{"next", "install", "finish"} {
		nodes := render()
		n := node(t, nodes, id)
		t.Logf("page%d: %s=(%.0f,%.0f,%.0f,%.0f)", page+1, id, n.X, n.Y, n.W, n.H)
		for _, number := range []string{"1", "2", "3"} {
			badge := node(t, nodes, "step-badge-"+number)
			label := node(t, nodes, "step-number-"+number)
			if label.X != badge.X || label.Y != badge.Y || label.W != badge.W || label.H != badge.H ||
				label.Style.Align != ui.Center || label.Style.VAlign != ui.Center {
				t.Errorf("step %s is not centered: badge=(%.1f,%.1f,%.1f,%.1f) label=(%.1f,%.1f,%.1f,%.1f)",
					number, badge.X, badge.Y, badge.W, badge.H, label.X, label.Y, label.W, label.H)
			}
		}
		runtime.Walk(nodes, func(n *ui.VNode) bool {
			if n.Tag == "glyph" && (!ui.HasGlyph(n.Props.Icon) || n.Props.Icon == "") {
				t.Errorf("missing glyph icon: %+v", n.Props)
			}
			if n.Y < 0 || n.Y+n.H > WindowHeight+0.1 || n.X < 0 || n.X+n.W > WindowWidth+0.1 {
				t.Errorf("out of bounds %s/%s: %.0f %.0f %.0f %.0f", n.ID(), n.Tag, n.X, n.Y, n.W, n.H)
			}
			return false
		})
		if page < 2 {
			click(t, render, id)
		}
	}
}

type paintContext struct{}

func (*paintContext) Width() float32                                                             { return WindowWidth }
func (*paintContext) Height() float32                                                            { return WindowHeight }
func (*paintContext) DPI() float32                                                               { return 96 }
func (*paintContext) Clear(ui.PaintColor)                                                        {}
func (*paintContext) FillRect(float32, float32, float32, float32, ui.PaintColor)                 {}
func (*paintContext) FillRoundedRect(float32, float32, float32, float32, float32, ui.PaintColor) {}
func (*paintContext) DrawRect(float32, float32, float32, float32, ui.PaintColor, float32)        {}
func (*paintContext) DrawLine(float32, float32, float32, float32, ui.PaintColor, float32)        {}
func (*paintContext) DrawText(string, float32, float32, float32, float32, ui.PaintTextStyle)     {}
func (*paintContext) DrawImage([]byte, float32, float32, float32, float32)                       {}
func (*paintContext) DrawPixels([]byte, int, int, float32, float32, float32, float32)            {}
func (*paintContext) PushClip(float32, float32, float32, float32)                                {}
func (*paintContext) PopClip()                                                                   {}
func (*paintContext) MeasureText(text string, _ float32, style ui.PaintTextStyle) (float32, float32) {
	return float32(len([]rune(text))) * style.FontSize, style.FontSize * 1.4
}
