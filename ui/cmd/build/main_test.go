package main

import (
	"debug/buildinfo"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNestedBuildUsesRunningToolchain(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":  "module toolchainprobe\n\ngo 1.23\n",
		"main.go": "package main\nfunc main() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GO_BUILD_TOOLCHAIN_HELPER", "1")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("CGO_ENABLED", "0")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestBuildToolchainHelper$")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("nested build without PATH: %v\n%s", err, out)
	}
	info, err := buildinfo.ReadFile(filepath.Join(dir, "probe.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if info.GoVersion != runtime.Version() {
		t.Fatalf("built by %s, want %s", info.GoVersion, runtime.Version())
	}
}

func TestBuildTargetUsesNestedModuleRoot(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "app")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "go.mod"), []byte("module nested\n\ngo 1.23\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gotDir, gotPkg := buildTarget(nested)
	if gotDir != nested || gotPkg != "." {
		t.Fatalf("nested build target = %q, %q", gotDir, gotPkg)
	}
	gotDir, gotPkg = buildTarget("./ui")
	if gotDir != "." || gotPkg != "./ui" {
		t.Fatalf("workspace package build target = %q, %q", gotDir, gotPkg)
	}
}

func TestBuildToolchainHelper(t *testing.T) {
	if os.Getenv("GO_BUILD_TOOLCHAIN_HELPER") != "1" {
		return
	}
	os.Args = []string{"build", "-o", "probe.exe", "."}
	flag.CommandLine = flag.NewFlagSet("build", flag.ExitOnError)
	main()
	os.Exit(0)
}
