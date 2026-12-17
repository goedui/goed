// 编译应用并把同目录的 icon.ico 写进 exe。
//
//	go run ./ui/cmd/build -ldflag "-s -w -H windowsgui" -o imgen.exe ./imgen
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func main() {
	out := flag.String("o", "", "输出的 exe 路径")
	ldflag := flag.String("ldflag", "", "传给 go build -ldflags")
	ldflags := flag.String("ldflags", "", "同 -ldflag")
	goTool := flag.String("go", defaultGoTool(), "用于编译应用的 Go 可执行文件")
	flag.Parse()
	pkg := "."
	if flag.NArg() > 0 {
		pkg = flag.Arg(0)
	}
	if *out == "" {
		*out = defaultOut(pkg)
	}
	buildDir, buildPkg := buildTarget(pkg)
	if !filepath.IsAbs(*out) {
		if cwd, err := os.Getwd(); err == nil {
			*out = filepath.Join(cwd, *out)
		}
	}
	// Windows 默认是 PIE。BeginUpdateResource 无法给动态基址的 exe 追加图标。
	args := []string{"build", "-buildmode=exe", "-o", *out}
	if flags := firstNonEmpty(*ldflags, *ldflag); flags != "" {
		args = append(args, "-ldflags", flags)
	}
	args = append(args, buildPkg)
	fmt.Printf("Go compiler: %s\n", *goTool)
	cmd := exec.Command(*goTool, args...)
	cmd.Dir = buildDir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		os.Exit(1)
	}
	ico := filepath.Join(pkgDir(pkg), "icon.ico")
	if _, err := os.Stat(ico); err != nil {
		return
	}
	if err := stamp(*out, ico); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Keep nested builds on the toolchain that ran this helper, not PATH's Go.
func defaultGoTool() string {
	name := "go"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(runtime.GOROOT(), "bin", name)
}

func pkgDir(pkg string) string {
	if pkg == "" || pkg == "." {
		return "."
	}
	if strings.Contains(pkg, ":") || strings.HasPrefix(pkg, ".") || strings.HasPrefix(pkg, "/") || strings.HasPrefix(pkg, `\`) {
		return pkg
	}
	return pkg
}

func buildTarget(pkg string) (dir, target string) {
	dir, target = ".", pkg
	if moduleDir := pkgDir(pkg); moduleDir != "." {
		if _, err := os.Stat(filepath.Join(moduleDir, "go.mod")); err == nil {
			dir, target = moduleDir, "."
		}
	}
	return dir, target
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func defaultOut(pkg string) string {
	name := filepath.Base(pkgDir(pkg))
	if name == "." || name == "" {
		name = "app"
	}
	return name + ".exe"
}
