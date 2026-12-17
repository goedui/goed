package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/goedui/goed/ui/cmd/publish/internal/bundle"
	"github.com/goedui/goed/ui/cmd/publish/internal/winicon"
)

const defaultLDFlags = "-s -w -H windowsgui"

func sourceDirectory() (string, error) {
	_, source, _, ok := runtime.Caller(0)
	if !ok || !filepath.IsAbs(source) {
		return "", fmt.Errorf("请通过源码运行: go run ./ui/cmd/publish")
	}
	dir := filepath.Dir(source)
	if _, err := os.Stat(filepath.Join(dir, "installer", "main.go")); err != nil {
		return "", err
	}
	return dir, nil
}
func publish(opts options, stdout, stderr io.Writer) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("请在 Windows 上运行发布工具")
	}
	source, err := sourceDirectory()
	if err != nil {
		return err
	}
	var icon []byte
	if opts.IconPath != "" {
		data, err := os.ReadFile(opts.IconPath)
		if err != nil {
			return err
		}
		icon, err = winicon.Normalize(data)
		if err != nil {
			return fmt.Errorf("项目图标: %w", err)
		}
	}
	if err = os.MkdirAll(opts.WorkRoot, 0755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(opts.WorkRoot, "goed-publish-")
	if err != nil {
		return err
	}
	if !opts.KeepWork {
		defer os.RemoveAll(work)
	} else {
		fmt.Fprintln(stdout, "中间文件:", work)
	}
	app, stub := filepath.Join(work, "app.exe"), filepath.Join(work, "installer.exe")
	fmt.Fprintln(stdout, "[1/3] 构建应用:", opts.Project)
	if err = build(opts.Project, ".", app, opts.Arch, stdout, stderr); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "[2/3] 构建原生 UI 安装向导")
	if err = build(source, "./installer", stub, opts.Arch, stdout, stderr); err != nil {
		return err
	}
	appInfo := winicon.VersionInfo{
		FileDescription:  opts.Name,
		ProductName:      opts.Name,
		CompanyName:      opts.Publisher,
		FileVersion:      opts.Version,
		ProductVersion:   opts.Version,
		OriginalFilename: opts.Executable,
		InternalName:     opts.Name,
	}
	if err = winicon.StampWithMeta(app, icon, appInfo); err != nil {
		return err
	}
	stubInfo := appInfo
	stubInfo.FileDescription = opts.Name + " 安装程序"
	stubInfo.OriginalFilename = filepath.Base(opts.Output)
	if err = winicon.StampWithMeta(stub, icon, stubInfo); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "[3/3] 压缩应用并生成单文件安装包")
	if err = os.MkdirAll(filepath.Dir(opts.Output), 0755); err != nil {
		return err
	}
	outputStage := filepath.Join(filepath.Dir(opts.Output), ".temp")
	if err = os.MkdirAll(outputStage, 0755); err != nil {
		return err
	}
	out, err := os.CreateTemp(outputStage, "goed-publish-*.exe")
	if err != nil {
		return err
	}
	tmp := out.Name()
	defer os.Remove(tmp)
	defer out.Close()
	input, err := os.Open(stub)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, input)
	input.Close()
	if err != nil {
		return err
	}
	if err = bundle.Append(out, opts.Metadata, app, icon); err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	check, err := bundle.Open(tmp)
	if err != nil {
		return err
	}
	check.Close()
	if err = os.Rename(tmp, opts.Output); err != nil {
		return fmt.Errorf("替换输出失败（请先关闭正在运行的安装包）: %w", err)
	}
	info, err := os.Stat(opts.Output)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "发布成功: %s (%.2f MB)\n", opts.Output, float64(info.Size())/(1<<20))
	return nil
}
func build(dir, target, output, arch string, stdout, stderr io.Writer) error {
	tool := filepath.Join(runtime.GOROOT(), "bin", "go.exe")
	cmd := exec.Command(tool, "build", "-mod=readonly", "-buildmode=exe", "-trimpath", "-ldflags="+defaultLDFlags, "-o", output, target)
	cmd.Dir = dir
	cmd.Env = buildEnvironment(os.Environ(), arch)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("构建 %s: %w", target, err)
	}
	return nil
}
func buildEnvironment(env []string, arch string) []string {
	blocked := map[string]bool{"GOOS": true, "GOARCH": true, "GOFLAGS": true, "GOWORK": true, "CGO_ENABLED": true}
	var result []string
	for _, item := range env {
		key, _, _ := strings.Cut(item, "=")
		if !blocked[strings.ToUpper(key)] {
			result = append(result, item)
		}
	}
	return append(result, "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0", "GOFLAGS=", "GOWORK=off")
}
