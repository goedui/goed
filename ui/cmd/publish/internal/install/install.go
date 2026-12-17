// Package install owns validation and transactional per-user installation.
package install

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/goedui/goed/ui/cmd/publish/internal/bundle"
)

// ErrNonEmptyDirectory indicates the target directory already contains files and
// requires explicit user consent (Options.AllowNonEmpty) before installation.
var ErrNonEmptyDirectory = errors.New("目标目录已有文件，请先勾选同意覆盖同名文件后再继续安装")

type Options struct {
	Directory, ShortcutName string
	Desktop, StartMenu      bool
	AllowNonEmpty           bool
}
type Payload interface{ Extract(string) error }
type LinkCreator func(target, dir, name, icon string, desktop, startMenu bool) (func(), error)

func DefaultDirectory(meta bundle.Metadata) string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(base, "Programs", strings.TrimSuffix(meta.Executable, filepath.Ext(meta.Executable)))
}

func ValidateDirectory(dir string) error {
	return ValidateDirectoryWithOptions(dir, false)
}

func ValidateDirectoryWithOptions(dir string, allowNonEmpty bool) error {
	if dir != strings.TrimSpace(dir) || !filepath.IsAbs(dir) || strings.ContainsAny(dir, "\r\n\x00") {
		return errors.New("请输入绝对安装全路径，例如 C:\\Users\\你的账户\\Apps\\应用名")
	}
	clean := filepath.Clean(dir)
	if clean != dir {
		return errors.New("安装路径不可包含 ..、重复分隔符或末尾分隔符")
	}
	if filepath.Dir(clean) == clean {
		return errors.New("不可直接安装到磁盘根目录")
	}
	// Reject reparse points/symlinks and paths which traverse a file.
	for path := clean; ; path = filepath.Dir(path) {
		if err := bundle.SafeName(filepath.Base(path)); err != nil && filepath.Dir(path) != path {
			return fmt.Errorf("安装目录名称无效: %w", err)
		}
		info, err := os.Lstat(path)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return errors.New("安装路径不能是文件、符号链接或目录联接")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if filepath.Dir(path) == path {
			break
		}
	}
	entries, err := os.ReadDir(clean)
	if err == nil && len(entries) > 0 && !allowNonEmpty {
		return ErrNonEmptyDirectory
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func ValidateOptions(opts Options) error {
	if err := ValidateDirectoryWithOptions(opts.Directory, opts.AllowNonEmpty); err != nil {
		return err
	}
	if opts.Desktop || opts.StartMenu {
		if err := bundle.SafeName(opts.ShortcutName); err != nil {
			return fmt.Errorf("快捷方式名称: %w", err)
		}
	}
	return nil
}

// Run stages all files before committing; on failure only files written or
// overwritten by this run are rolled back, leaving unrelated user files intact.
func Run(payload Payload, meta bundle.Metadata, opts Options, links LinkCreator) (string, error) {
	if err := ValidateOptions(opts); err != nil {
		return "", err
	}
	parent := filepath.Dir(opts.Directory)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(parent, ".goed-install-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err = payload.Extract(stage); err != nil {
		return "", fmt.Errorf("解压失败: %w", err)
	}
	if err = ValidateOptions(opts); err != nil {
		return "", err
	}

	entries, readErr := os.ReadDir(opts.Directory)
	nonEmpty := readErr == nil && len(entries) > 0

	var undoInstall func()
	if nonEmpty {
		backup, berr := os.MkdirTemp(parent, ".goed-backup-")
		if berr != nil {
			return "", berr
		}
		defer os.RemoveAll(backup)
		undo, merr := mergeStageIntoDir(stage, opts.Directory, backup)
		if merr != nil {
			return "", fmt.Errorf("安装失败: %w", merr)
		}
		undoInstall = undo
	} else {
		existed := readErr == nil
		if existed {
			if err = os.Remove(opts.Directory); err != nil {
				return "", err
			}
		}
		if err = commitDirectory(stage, opts.Directory); err != nil {
			if existed {
				_ = os.Mkdir(opts.Directory, 0755)
			}
			return "", fmt.Errorf("安装失败: %w", err)
		}
		undoInstall = func() {
			_ = os.RemoveAll(opts.Directory)
			if existed {
				_ = os.Mkdir(opts.Directory, 0755)
			}
		}
	}

	committed := false
	defer func() {
		if !committed && undoInstall != nil {
			undoInstall()
		}
	}()
	exe := filepath.Join(opts.Directory, meta.Executable)
	if opts.Desktop || opts.StartMenu {
		icon := exe
		if meta.Icon != "" {
			icon = filepath.Join(opts.Directory, meta.Icon)
		}
		rollback, err := links(exe, opts.Directory, opts.ShortcutName, icon, opts.Desktop, opts.StartMenu)
		if err != nil {
			if rollback != nil {
				rollback()
			}
			return "", fmt.Errorf("创建快捷方式失败: %w", err)
		}
	}
	committed = true
	notifyShellInstalled(exe)
	return exe, nil
}

type mergeUndoOp struct {
	target     string
	backup     string
	createdDir bool
	replaced   bool
}

// mergeStageIntoDir moves extracted files from stage into an existing non-empty
// target directory. Existing same-name files are backed up first so any error
// cleanly restores the directory to its exact pre-install state.
func mergeStageIntoDir(stage, target, backup string) (func(), error) {
	var ops []mergeUndoOp
	undo := func() {
		for i := len(ops) - 1; i >= 0; i-- {
			op := ops[i]
			if op.createdDir {
				_ = os.Remove(op.target)
				continue
			}
			_ = os.Remove(op.target)
			if op.replaced && op.backup != "" {
				_ = commitDirectory(op.backup, op.target)
			}
		}
	}

	err := filepath.WalkDir(stage, func(src string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(stage, src)
		if err != nil || rel == "." {
			return err
		}
		dst := filepath.Join(target, rel)
		if d.IsDir() {
			info, err := os.Lstat(dst)
			if err == nil {
				if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
					return fmt.Errorf("目标路径 %s 已存在同名文件或链接，无法创建目录", rel)
				}
				return nil
			}
			if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err := os.Mkdir(dst, 0755); err != nil {
				return err
			}
			ops = append(ops, mergeUndoOp{target: dst, createdDir: true})
			return nil
		}

		replaced := false
		backupPath := ""
		if info, err := os.Lstat(dst); err == nil {
			if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
				return fmt.Errorf("目标路径 %s 已存在同名目录或链接，无法覆盖为文件", rel)
			}
			backupPath = filepath.Join(backup, rel)
			if err := os.MkdirAll(filepath.Dir(backupPath), 0755); err != nil {
				return err
			}
			if err := commitDirectory(dst, backupPath); err != nil {
				return fmt.Errorf("无法备份已有文件 %s: %w", rel, err)
			}
			replaced = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}

		if err := commitDirectory(src, dst); err != nil {
			if replaced {
				_ = commitDirectory(backupPath, dst)
			}
			return fmt.Errorf("无法写入文件 %s: %w", rel, err)
		}
		ops = append(ops, mergeUndoOp{target: dst, backup: backupPath, replaced: replaced})
		return nil
	})
	if err != nil {
		undo()
		return nil, err
	}
	return undo, nil
}
func Launch(exe string) error {
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("无法启动应用: %w", err)
	}
	return cmd.Process.Release()
}
