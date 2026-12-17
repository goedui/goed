//go:build windows

package install

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteLinkOverwriteAndRollback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "xcmapi.lnk")
	if err := os.WriteFile(path, []byte("old-shortcut"), 0600); err != nil {
		t.Fatal(err)
	}

	// Existing desktop / start menu shortcuts with the same name are overwritten directly.
	undo, err := writeLink(path, func(dst string) error {
		return os.WriteFile(dst, []byte("new-shortcut"), 0600)
	})
	if err != nil {
		t.Fatalf("expected overwrite to succeed: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "new-shortcut" {
		t.Fatalf("expected overwritten shortcut, got %q (err=%v)", string(got), err)
	}

	// Rolling back restores the previous shortcut instead of deleting it.
	undo()
	got, err = os.ReadFile(path)
	if err != nil || string(got) != "old-shortcut" {
		t.Fatalf("expected rollback to restore old shortcut, got %q (err=%v)", string(got), err)
	}

	// Overwrite failure still returns an undo that restores the original content.
	undo, err = writeLink(path, func(dst string) error {
		_ = os.WriteFile(dst, []byte("partial"), 0600)
		return errors.New("save failed")
	})
	if err == nil || undo == nil {
		t.Fatalf("expected failure and rollback func, got err=%v hasUndo=%v", err, undo != nil)
	}
	undo()
	got, err = os.ReadFile(path)
	if err != nil || string(got) != "old-shortcut" {
		t.Fatalf("expected failed overwrite rollback to restore old shortcut, got %q (err=%v)", string(got), err)
	}
}

func TestWriteLinkNewAndRejectDirectory(t *testing.T) {
	dir := t.TempDir()
	fresh := filepath.Join(dir, "fresh.lnk")

	// Creating a new shortcut removes it on rollback.
	undo, err := writeLink(fresh, func(dst string) error {
		return os.WriteFile(dst, []byte("fresh-link"), 0600)
	})
	if err != nil {
		t.Fatal(err)
	}
	undo()
	if _, err := os.Stat(fresh); !os.IsNotExist(err) {
		t.Fatalf("expected new shortcut to be removed on rollback, err=%v", err)
	}

	// Overwrite rejects non-regular targets such as directories.
	subdir := filepath.Join(dir, "not-a-file.lnk")
	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := writeLink(subdir, func(string) error { return nil }); err == nil {
		t.Fatal("expected overwrite to reject directory target")
	}
}

func TestMakeLinkOverwritesExistingShortcut(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	result, _, _ := coInitialize.Call(0, 2)
	if err := hresult(result); err != nil {
		t.Fatal(err)
	}
	defer coUninitialize.Call()

	dir := t.TempDir()
	exe1 := filepath.Join(dir, "old.exe")
	exe2 := filepath.Join(dir, "new.exe")
	lnk := filepath.Join(dir, "xcmapi.lnk")
	if err := os.WriteFile(exe1, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe2, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := writeLink(lnk, func(dst string) error {
		return makeLink(dst, exe1, dir, exe1)
	}); err != nil {
		t.Fatalf("first link failed: %v", err)
	}
	firstData, err := os.ReadFile(lnk)
	if err != nil || len(firstData) == 0 {
		t.Fatalf("expected valid first lnk: %v", err)
	}

	if _, err := writeLink(lnk, func(dst string) error {
		return makeLink(dst, exe2, dir, exe2)
	}); err != nil {
		t.Fatalf("overwrite link via IShellLinkW failed: %v", err)
	}
	secondData, err := os.ReadFile(lnk)
	if err != nil || len(secondData) == 0 {
		t.Fatalf("expected valid overwritten lnk: %v", err)
	}
	if string(firstData) == string(secondData) {
		t.Fatal("expected overwritten lnk content to point to the new target")
	}
}
