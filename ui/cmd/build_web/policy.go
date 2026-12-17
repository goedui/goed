package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/andybalholm/brotli"
)

type buildConfig struct {
	BrotliLevel int `json:"brotliLevel"`
	MaxBytes    int `json:"maxBytes"`
}

func readBuildConfig(project string, explicitLevel int) (buildConfig, error) {
	config := buildConfig{BrotliLevel: brotli.DefaultCompression}
	data, err := os.ReadFile(filepath.Join(project, "web", "build.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return config, err
	}
	if err == nil {
		if err := json.Unmarshal(data, &config); err != nil {
			return config, fmt.Errorf("invalid web/build.json: %w", err)
		}
	}
	if explicitLevel >= 0 {
		config.BrotliLevel = explicitLevel
	}
	if config.BrotliLevel < brotli.BestSpeed || config.BrotliLevel > brotli.BestCompression || config.MaxBytes < 0 {
		return config, errors.New("web/build.json requires brotliLevel 0-11 and a nonnegative maxBytes")
	}
	return config, nil
}

// Inspect the selected Web dependency graph, so native-only HTTP is allowed.
func checkWebImports(project string) error {
	cmd := exec.Command("go", "list", "-deps", "-f", `{{.ImportPath}} {{join .Imports " "}}`, ".")
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("inspect Web dependencies: %w\n%s", err, output)
	}
	return validateWebImports(string(output))
}

func validateWebImports(graph string) error {
	var importers []string
	for _, line := range strings.Split(graph, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		for _, dependency := range fields[1:] {
			if dependency == "net/http" {
				importers = append(importers, fields[0])
				break
			}
		}
	}
	if len(importers) > 0 {
		return fmt.Errorf("Web builds must use ui.Fetch (browser fetch), not Go net/http; imported by: %s. Move native HTTP code to files tagged //go:build !js || !wasm. See ui/NETWORK.md", strings.Join(importers, ", "))
	}
	return nil
}
