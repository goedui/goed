package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebBuildRejectsGoHTTP(t *testing.T) {
	if err := validateWebImports("\nexample/app github.com/goedui/goed/ui\nnet/http/header internal/ascii\n"); err != nil {
		t.Fatal(err)
	}
	err := validateWebImports("net/http bytes\nexample/app net/http fmt\nexample/sdk context net/http\n")
	if err == nil || !strings.Contains(err.Error(), "example/app, example/sdk") || !strings.Contains(err.Error(), "ui.Fetch") {
		t.Fatalf("missing actionable dependency error: %v", err)
	}
}

func TestProjectBuildConfigAndExplicitOverride(t *testing.T) {
	project := t.TempDir()
	if err := os.Mkdir(filepath.Join(project, "web"), 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(project, "web", "build.json")
	if err := os.WriteFile(file, []byte(`{"brotliLevel":11,"maxBytes":2000000}`), 0644); err != nil {
		t.Fatal(err)
	}
	config, err := readBuildConfig(project, -1)
	if err != nil || config.BrotliLevel != 11 || config.MaxBytes != 2000000 {
		t.Fatalf("project settings ignored: %+v %v", config, err)
	}
	config, err = readBuildConfig(project, 6)
	if err != nil || config.BrotliLevel != 6 || config.MaxBytes != 2000000 {
		t.Fatalf("explicit level should override project level: %+v %v", config, err)
	}
}

func TestWebDependencyCheckHonorsNativeBuildTag(t *testing.T) {
	project := t.TempDir()
	files := map[string]string{
		"go.mod":    "module example.com/web-policy-test\n\ngo 1.23\n",
		"main.go":   "package main\nfunc main() {}\n",
		"native.go": "//go:build !js || !wasm\n\npackage main\nimport _ \"net/http\"\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(project, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkWebImports(project); err != nil {
		t.Fatalf("native HTTP should be excluded: %v", err)
	}
	if err := os.WriteFile(filepath.Join(project, "web.go"), []byte("//go:build js && wasm\n\npackage main\nimport _ \"net/http\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := checkWebImports(project); err == nil || !strings.Contains(err.Error(), "example.com/web-policy-test") {
		t.Fatalf("Web HTTP should identify the importing application: %v", err)
	}
}
