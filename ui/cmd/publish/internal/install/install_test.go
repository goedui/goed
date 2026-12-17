package install

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/goedui/goed/ui/cmd/publish/internal/bundle"
)

type payloadFunc func(string) error

func (f payloadFunc) Extract(dir string) error { return f(dir) }
func payload() Payload {
	return payloadFunc(func(dir string) error { return os.WriteFile(filepath.Join(dir, "app.exe"), []byte("app"), 0700) })
}
func TestInstallAndShortcutChoices(t *testing.T) {
	for _, choices := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		opts := Options{Directory: filepath.Join(t.TempDir(), "新目录"), ShortcutName: "我的应用", Desktop: choices[0], StartMenu: choices[1]}
		meta := bundle.Metadata{Executable: "app.exe", Icon: "icon.ico"}
		called := false
		exe, err := Run(payload(), meta, opts, func(target, dir, name, icon string, desktop, start bool) (func(), error) {
			called = true
			if target != filepath.Join(opts.Directory, "app.exe") || icon != filepath.Join(opts.Directory, "icon.ico") || dir != opts.Directory || name != opts.ShortcutName || desktop != choices[0] || start != choices[1] {
				t.Fatal("wrong link parameters")
			}
			return nil, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if called != (choices[0] || choices[1]) {
			t.Fatal("shortcut toggle ignored")
		}
		if _, err = os.Stat(exe); err != nil {
			t.Fatal(err)
		}
	}
}
func TestRollbackAndRetry(t *testing.T) {
	opts := Options{Directory: filepath.Join(t.TempDir(), "app"), ShortcutName: "app", Desktop: true}
	meta := bundle.Metadata{Executable: "app.exe"}
	os.Mkdir(opts.Directory, 0755)
	rolled := false
	_, err := Run(payload(), meta, opts, func(string, string, string, string, bool, bool) (func(), error) {
		return func() { rolled = true }, errors.New("link failed")
	})
	if err == nil || !rolled {
		t.Fatal("failure not rolled back")
	}
	entries, err := os.ReadDir(opts.Directory)
	if err != nil || len(entries) != 0 {
		t.Fatalf("empty directory not restored: %v", err)
	}
	opts.Desktop = false
	if _, err = Run(payload(), meta, opts, nil); err != nil {
		t.Fatal("retry:", err)
	}
}
func TestExtractFailurePreservesExistingFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "owned.txt")
	os.WriteFile(file, []byte("keep"), 0600)
	if _, err := Run(payload(), bundle.Metadata{}, Options{Directory: dir}, nil); err == nil {
		t.Fatal("overwrote nonempty dir")
	}
	if data, _ := os.ReadFile(file); string(data) != "keep" {
		t.Fatal("user file lost")
	}
	target := filepath.Join(t.TempDir(), "app")
	if _, err := Run(payloadFunc(func(string) error { return errors.New("bad zip") }), bundle.Metadata{}, Options{Directory: target}, nil); err == nil {
		t.Fatal("ignored extract failure")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("partial installation remains")
	}
}
func TestPathValidation(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"", "relative", filepath.VolumeName(root) + string(filepath.Separator), filepath.Join(root, "CON"), root + string(filepath.Separator), root + " "} {
		if ValidateDirectory(dir) == nil {
			t.Errorf("accepted %q", dir)
		}
	}
	if err := ValidateDirectory(filepath.Join(root, "中文 空格")); err != nil {
		t.Fatal(err)
	}
	if err := ValidateOptions(Options{Directory: filepath.Join(root, "app"), Desktop: true, ShortcutName: "../bad"}); err == nil {
		t.Fatal("unsafe shortcut")
	}
	if err := Launch(filepath.Join(root, "missing.exe")); err == nil {
		t.Fatal("ignored launch failure")
	}
}

func TestAllowNonEmptyDirectoryOverwriteAndRollback(t *testing.T) {
	dir := t.TempDir()
	keepFile := filepath.Join(dir, "owned.txt")
	oldExe := filepath.Join(dir, "app.exe")
	subKeep := filepath.Join(dir, "sub", "keep.txt")
	if err := os.MkdirAll(filepath.Dir(subKeep), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keepFile, []byte("keep-user"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldExe, []byte("old-app"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(subKeep, []byte("keep-sub"), 0600); err != nil {
		t.Fatal(err)
	}

	richPayload := payloadFunc(func(stage string) error {
		if err := os.WriteFile(filepath.Join(stage, "app.exe"), []byte("new-app"), 0700); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(stage, "assets"), 0755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(stage, "assets", "data.bin"), []byte("payload"), 0600)
	})
	meta := bundle.Metadata{Executable: "app.exe"}

	// 默认不允许非空目录安装。
	if _, err := Run(richPayload, meta, Options{Directory: dir}, nil); !errors.Is(err, ErrNonEmptyDirectory) {
		t.Fatalf("expected ErrNonEmptyDirectory, got %v", err)
	}

	// 允许覆盖时若快捷方式失败，必须恢复被覆盖的同名原文件且保留用户其它文件。
	opts := Options{Directory: dir, ShortcutName: "app", Desktop: true, AllowNonEmpty: true}
	if _, err := Run(richPayload, meta, opts, func(string, string, string, string, bool, bool) (func(), error) {
		return nil, errors.New("shortcut fail")
	}); err == nil {
		t.Fatal("expected shortcut error")
	}
	if got, _ := os.ReadFile(oldExe); string(got) != "old-app" {
		t.Fatalf("overwritten file not restored after rollback: %q", string(got))
	}
	if got, _ := os.ReadFile(keepFile); string(got) != "keep-user" {
		t.Fatalf("unrelated user file damaged: %q", string(got))
	}
	if got, _ := os.ReadFile(subKeep); string(got) != "keep-sub" {
		t.Fatalf("unrelated nested file damaged: %q", string(got))
	}
	if _, err := os.Stat(filepath.Join(dir, "assets")); !os.IsNotExist(err) {
		t.Fatalf("newly created dir not removed on rollback: %v", err)
	}

	// 允许覆盖且全部成功：覆盖同名文件，保留无关文件，写入新文件。
	opts.Desktop = false
	exe, err := Run(richPayload, meta, opts, nil)
	if err != nil {
		t.Fatalf("allow non-empty install failed: %v", err)
	}
	if exe != oldExe {
		t.Fatalf("unexpected exe path: %q", exe)
	}
	if got, _ := os.ReadFile(oldExe); string(got) != "new-app" {
		t.Fatalf("expected overwritten app.exe, got %q", string(got))
	}
	if got, _ := os.ReadFile(keepFile); string(got) != "keep-user" {
		t.Fatalf("unrelated user file lost: %q", string(got))
	}
	if got, _ := os.ReadFile(subKeep); string(got) != "keep-sub" {
		t.Fatalf("unrelated nested file lost: %q", string(got))
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "assets", "data.bin")); string(got) != "payload" {
		t.Fatalf("new file missing: %q", string(got))
	}
}
