// Package wizard contains the shared, native goed UI installation pages.
package wizard

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/goedui/goed/ui"
	"github.com/goedui/goed/ui/cmd/publish/internal/bundle"
	"github.com/goedui/goed/ui/cmd/publish/internal/install"
)

type Dependencies struct {
	Directory     string
	RequiredBytes uint64
	DiskSpace     func(string) (freeBytes, totalBytes uint64, ok bool)
	Browse        func() (string, bool, error)
	Install       func(install.Options) (string, error)
	Launch        func(string) error
	Close         func()
	Busy          func(bool)
	Async         func(func())
	Post          func(func())
}

type state struct {
	Step              int
	Options           install.Options
	DefaultDirectory  string
	RequiredBytes     uint64
	FreeBytes         uint64
	TotalBytes        uint64
	HasDiskInfo       bool
	DirNonEmpty       bool
	DirError          string
	Error, Executable string
	Busy              bool
}

type actions struct {
	Path, Name                                            func(string)
	Desktop, StartMenu, AllowNonEmpty                     func(bool)
	Browse, ResetPath, Back, Next, Install, Finish, Close func()
}

func New(meta bundle.Metadata, preview []byte, deps Dependencies) *ui.ComponentDef {
	if deps.Directory == "" {
		deps.Directory = install.DefaultDirectory(meta)
	}
	if deps.DiskSpace == nil {
		deps.DiskSpace = install.DiskSpace
	}
	if deps.Browse == nil {
		deps.Browse = func() (string, bool, error) {
			return ui.OpenFolder("选择安装目录")
		}
	}
	if deps.Async == nil {
		deps.Async = func(fn func()) { go fn() }
	}
	if deps.Post == nil {
		deps.Post = ui.NewUIDispatcher().Post
	}
	if deps.Close == nil {
		deps.Close = ui.CloseWindow
	}
	if deps.Launch == nil {
		deps.Launch = install.Launch
	}
	inspectDir := func(s *state) {
		err := install.ValidateDirectory(s.Options.Directory)
		switch {
		case errors.Is(err, install.ErrNonEmptyDirectory):
			s.DirNonEmpty = true
			if s.Options.AllowNonEmpty {
				s.DirError = ""
			} else {
				s.DirError = err.Error()
			}
		case err != nil:
			s.DirNonEmpty = false
			s.DirError = err.Error()
		default:
			s.DirNonEmpty = false
			s.DirError = ""
		}
		free, total, ok := deps.DiskSpace(s.Options.Directory)
		s.FreeBytes, s.TotalBytes, s.HasDiskInfo = free, total, ok
	}
	return ui.Component(func(_ *ui.SetupContext) func() *ui.VNode {
		initial := state{
			Step:             1,
			DefaultDirectory: deps.Directory,
			RequiredBytes:    deps.RequiredBytes,
			Options:          install.Options{Directory: deps.Directory, ShortcutName: meta.Name, Desktop: true, StartMenu: true},
		}
		inspectDir(&initial)
		ref := ui.Ref(initial)
		update := func(fn func(*state)) { s := ref.Get(); fn(&s); ref.Set(s) }
		setBusy := func(value bool) {
			update(func(s *state) { s.Busy = value })
			if deps.Busy != nil {
				deps.Busy(value)
			}
		}
		a := actions{}
		a.Path = func(value string) {
			update(func(s *state) {
				if s.Options.Directory != value {
					// 更换目标目录后默认重新取消覆盖同意，避免误覆盖新目录。
					s.Options.AllowNonEmpty = false
				}
				s.Options.Directory = value
				s.Error = ""
				inspectDir(s)
			})
		}
		a.AllowNonEmpty = func(value bool) {
			update(func(s *state) {
				s.Options.AllowNonEmpty = value
				s.Error = ""
				inspectDir(s)
			})
		}
		a.ResetPath = func() {
			if ref.Get().Busy {
				return
			}
			a.Path(deps.Directory)
		}
		a.Name = func(value string) { update(func(s *state) { s.Options.ShortcutName = value; s.Error = "" }) }
		a.Desktop = func(value bool) { update(func(s *state) { s.Options.Desktop = value; s.Error = "" }) }
		a.StartMenu = func(value bool) { update(func(s *state) { s.Options.StartMenu = value; s.Error = "" }) }
		a.Browse = func() {
			path, ok, err := deps.Browse()
			if err != nil {
				update(func(s *state) { s.Error = err.Error() })
			} else if ok {
				a.Path(path)
			}
		}
		a.Next = func() {
			current := ref.Get()
			if current.Busy {
				return
			}
			if err := install.ValidateDirectoryWithOptions(current.Options.Directory, current.Options.AllowNonEmpty); err != nil {
				update(func(s *state) {
					inspectDir(s)
					s.Error = err.Error()
				})
				return
			}
			update(func(s *state) { s.Step = 2; s.Error = "" })
		}
		a.Back = func() {
			if !ref.Get().Busy {
				update(func(s *state) { s.Step = 1; s.Error = ""; inspectDir(s) })
			}
		}
		a.Install = func() {
			current := ref.Get()
			if current.Busy {
				return
			}
			if err := install.ValidateOptions(current.Options); err != nil {
				update(func(s *state) { s.Error = err.Error() })
				return
			}
			update(func(s *state) { s.Error = "" })
			setBusy(true)
			deps.Async(func() {
				exe, err := deps.Install(current.Options)
				deps.Post(func() {
					setBusy(false)
					update(func(s *state) {
						if err != nil {
							s.Error = err.Error()
						} else {
							s.Step = 3
							s.Executable = exe
						}
					})
				})
			})
		}
		a.Finish = func() {
			current := ref.Get()
			if current.Busy {
				return
			}
			setBusy(true)
			deps.Async(func() {
				err := deps.Launch(current.Executable)
				deps.Post(func() {
					setBusy(false)
					if err != nil {
						update(func(s *state) { s.Error = err.Error() })
					} else {
						deps.Close()
					}
				})
			})
		}
		a.Close = func() {
			if !ref.Get().Busy {
				deps.Close()
			}
		}
		return func() *ui.VNode { return view(meta, preview, ref.Get(), a) }
	})
}

func formatBytes(bytes uint64) string {
	const (
		kb = 1024.0
		mb = 1024.0 * kb
		gb = 1024.0 * mb
		tb = 1024.0 * gb
	)
	v := float64(bytes)
	switch {
	case v >= tb:
		return fmt.Sprintf("%.1f TB", v/tb)
	case v >= gb:
		return fmt.Sprintf("%.1f GB", v/gb)
	case v >= mb:
		return fmt.Sprintf("%.1f MB", v/mb)
	case v >= kb:
		return fmt.Sprintf("%.0f KB", v/kb)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func volumeLabel(dir string) string {
	if vol := filepath.VolumeName(strings.TrimSpace(dir)); vol != "" {
		return vol
	}
	return "目标磁盘"
}

func shortcutSummary(opts install.Options) string {
	var items []string
	if opts.Desktop {
		items = append(items, "桌面")
	}
	if opts.StartMenu {
		items = append(items, "开始菜单")
	}
	if len(items) == 0 {
		return "未创建快捷方式"
	}
	return fmt.Sprintf("%s（%s）", strings.Join(items, "、"), opts.ShortcutName)
}
