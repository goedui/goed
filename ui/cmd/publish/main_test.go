package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelp(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"-h"}, &out, &out); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"-o", "windowsgui", "publish.json"} {
		if !strings.Contains(out.String(), text) {
			t.Errorf("missing %s", text)
		}
	}
	if strings.Contains(out.String(), "NSIS") {
		t.Fatal("old backend remains")
	}
}
func TestBothWorkingDirectories(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "wx")
	if err := os.Mkdir(project, 0755); err != nil {
		t.Fatal(err)
	}
	a, err := parseOptions([]string{"-o", "wx.pub.exe", "./wx"}, root, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	b, err := parseOptions([]string{"-o", "wx.pub.exe", "."}, project, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if a.Project != project || b.Project != project || a.Output != filepath.Join(root, "wx.pub.exe") || b.Output != filepath.Join(project, "wx.pub.exe") {
		t.Fatalf("wrong paths: %+v %+v", a, b)
	}
	if a.Executable != "wx.exe" || a.Icon != "" {
		t.Fatalf("bad defaults: %+v", a)
	}
}
func TestMetadataAndOverrides(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "中文 项目")
	os.Mkdir(project, 0755)
	os.WriteFile(filepath.Join(project, "publish.json"), []byte(`{"name":"演示","version":"2.0","icon":"assets/icon.png"}`), 0600)
	opts, err := parseOptions([]string{"-name", "测试", "-o", "setup.exe", project}, root, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.Name != "测试" || opts.Version != "2.0" || opts.Executable != "app.exe" || opts.Icon != "icon.ico" || opts.IconPath != filepath.Join(project, "assets", "icon.png") {
		t.Fatalf("bad metadata: %+v", opts)
	}
}
func TestInvalidOptions(t *testing.T) {
	root := t.TempDir()
	for _, data := range []string{`null`, `{} {}`, `{"unknown":1}`, `{"executable":"../app.exe"}`, `{"executable":"CON.exe"}`, `{"name":""}`} {
		os.WriteFile(filepath.Join(root, "publish.json"), []byte(data), 0600)
		if _, err := parseOptions([]string{"-o", "setup.exe", "."}, root, io.Discard); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
	os.Remove(filepath.Join(root, "publish.json"))
	for _, args := range [][]string{{"-arch", "wasm"}, {"-o", "x.zip"}, {".", "extra"}} {
		if _, err := parseOptions(args, root, io.Discard); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	opts, err := parseOptions([]string{"."}, root, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseOptions([]string{"-o", filepath.Join(root, opts.Executable), "."}, root, io.Discard); err == nil {
		t.Fatal("can overwrite app")
	}
}
func TestBuildFlagsAndEnvironment(t *testing.T) {
	if defaultLDFlags != "-s -w -H windowsgui" {
		t.Fatal(defaultLDFlags)
	}
	env := strings.Join(buildEnvironment([]string{"GOOS=js", "GOARCH=wasm", "GOFLAGS=-mod=vendor", "GOWORK=old", "CGO_ENABLED=1", "PATH=keep"}, "arm64"), "\n")
	for _, value := range []string{"GOOS=windows", "GOARCH=arm64", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0", "PATH=keep"} {
		if !strings.Contains(env, value) {
			t.Error(value)
		}
	}
	if strings.Contains(env, "wasm") || strings.Contains(env, "vendor") {
		t.Fatal(env)
	}
	if _, err := sourceDirectory(); err != nil {
		t.Fatal(err)
	}
}
