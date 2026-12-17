package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/goedui/goed/ui/cmd/publish/internal/bundle"
)

type options struct {
	bundle.Metadata
	Project, Output, WorkRoot, Arch, IconPath string
	KeepWork                                  bool
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func parseOptions(args []string, cwd string, output io.Writer) (options, error) {
	var result options
	var override bundle.Metadata
	flags := flag.NewFlagSet("publish", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.Usage = func() {
		fmt.Fprintln(output, `Usage: go run ./ui/cmd/publish [options] [project-directory]

基于 goed UI 的原生 Windows 安装包，无需外部打包工具。
默认构建: -buildmode=exe -trimpath -ldflags="-s -w -H windowsgui"
可选配置: <project>/publish.json。选项应放在项目目录之前。`)
		flags.PrintDefaults()
	}
	flags.StringVar(&result.Output, "o", "", "安装包输出路径（默认 <目录名>.pub.exe）")
	flags.StringVar(&override.Name, "name", "", "应用显示名称")
	flags.StringVar(&override.Version, "version", "", "应用版本")
	flags.StringVar(&override.Publisher, "publisher", "", "发布者")
	flags.StringVar(&override.ID, "id", "", "应用标识")
	flags.StringVar(&result.Arch, "arch", "amd64", "amd64 或 arm64")
	flags.BoolVar(&result.KeepWork, "keep-work", false, "保留 .temp 下的中间文件")
	if err := flags.Parse(args); err != nil {
		return result, err
	}
	if flags.NArg() > 1 {
		return result, errors.New("只允许一个项目目录，选项请放在目录之前")
	}
	project := "."
	if flags.NArg() == 1 {
		project = flags.Arg(0)
	}
	result.Project = resolve(cwd, project)
	info, err := os.Stat(result.Project)
	if err != nil {
		return result, err
	}
	if !info.IsDir() {
		return result, errors.New("项目必须是包含 main 包的目录")
	}
	base := filepath.Base(result.Project)
	slug := strings.Trim(unsafeName.ReplaceAllString(base, "-"), ".-_")
	if slug == "" {
		slug = "app"
	}
	result.Metadata = bundle.Metadata{Name: base, Version: "1.0.0", Publisher: base, ID: "io.goedui." + strings.ToLower(slug), Executable: slug + ".exe"}
	file, err := os.Open(filepath.Join(result.Project, "publish.json"))
	if err == nil {
		defer file.Close()
		decoder := json.NewDecoder(io.LimitReader(file, 16384))
		decoder.DisallowUnknownFields()
		value := &result.Metadata
		if err = decoder.Decode(&value); err != nil {
			return result, fmt.Errorf("publish.json: %w", err)
		}
		if value == nil {
			return result, errors.New("publish.json 不可为 null")
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			return result, errors.New("publish.json 只能有一个 JSON 对象")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	if override.Name != "" {
		result.Name = override.Name
	}
	if override.Version != "" {
		result.Version = override.Version
	}
	if override.Publisher != "" {
		result.Publisher = override.Publisher
	}
	if override.ID != "" {
		result.ID = override.ID
	}
	result.IconPath = result.Icon
	if result.IconPath != "" {
		result.IconPath = resolve(result.Project, result.IconPath)
	} else {
		for _, name := range []string{"icon.ico", "icon.png"} {
			path := filepath.Join(result.Project, name)
			if _, err := os.Stat(path); err == nil {
				result.IconPath = path
				break
			}
		}
	}
	result.Icon = ""
	if result.IconPath != "" {
		result.Icon = "icon.ico"
	}
	if err = result.Metadata.Validate(); err != nil {
		return result, err
	}
	if result.Arch != "amd64" && result.Arch != "arm64" {
		return result, errors.New("-arch 仅支持 amd64/arm64")
	}
	if result.Output == "" {
		result.Output = base + ".pub.exe"
	}
	result.Output = resolve(cwd, result.Output)
	if !strings.EqualFold(filepath.Ext(result.Output), ".exe") {
		return result, errors.New("-o 必须以 .exe 结尾")
	}
	if strings.EqualFold(result.Output, filepath.Join(result.Project, result.Executable)) {
		return result, errors.New("安装包不可覆盖应用 exe")
	}
	result.WorkRoot = filepath.Join(cwd, ".temp")
	return result, nil
}
func resolve(base, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Clean(filepath.Join(base, path))
}
