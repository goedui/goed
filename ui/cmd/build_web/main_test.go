package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/andybalholm/brotli"
)

func TestGoApplicationBuildPreservesFlags(t *testing.T) {
	cmd := buildApplication("project", "app.wasm")
	want := []string{"go", "build", "-trimpath", "-gcflags=all=-l",
		"-gcflags=github.com/goedui/goed/ui/...=", "-gcflags=sync=",
		"-gcflags=syscall/js=", "-gcflags=unicode/utf8=", "-gcflags=strings=",
		"-ldflags=-s -w", "-o", "app.wasm", "."}
	if !reflect.DeepEqual(cmd.Args, want) || cmd.Dir != "project" {
		t.Fatalf("Go build recipe changed: args %q, directory %q", cmd.Args, cmd.Dir)
	}
	wantEnv := []string{"GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0"}
	if !reflect.DeepEqual(cmd.Env[len(cmd.Env)-len(wantEnv):], wantEnv) {
		t.Fatalf("Go Web target changed: %q", cmd.Env)
	}
}

func TestWebOutputPublishesPublicAssetsAsOneDirectory(t *testing.T) {
	project := t.TempDir()
	public := filepath.Join(project, "public")
	if err := os.MkdirAll(public, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(public, "stations.json"), []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	files, err := webOutputFiles(project, []byte("html"), []byte("js"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("got %d output files, want generated files plus public assets", len(files))
	}
	dist := filepath.Join(project, "web", "dist")
	if err := os.MkdirAll(dist, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "old.txt"), []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := publishWebOutput(dist, files); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dist, "old.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old site file remains after replacement: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(dist, "stations.json")); err != nil || string(data) != "[]" {
		t.Fatalf("public asset was not published: %q %v", data, err)
	}
}

func TestWebOutputRejectsInvalidPathBeforeReplacingPreviousSite(t *testing.T) {
	dist := filepath.Join(t.TempDir(), "dist")
	if err := os.Mkdir(dist, 0755); err != nil {
		t.Fatal(err)
	}
	previous := filepath.Join(dist, "index.html")
	if err := os.WriteFile(previous, []byte("previous"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := publishWebOutput(dist, []webFile{{Name: "../escape", Data: []byte("invalid")}}); err == nil {
		t.Fatal("accepted an output path outside the staging directory")
	}
	if data, err := os.ReadFile(previous); err != nil || string(data) != "previous" {
		t.Fatalf("previous site changed after rejected output: %q %v", data, err)
	}
}

func TestWebOutputLocationKeepsProjectInputsOutsidePublishedDirectory(t *testing.T) {
	project := t.TempDir()
	if err := validateOutputLocation(project, filepath.Join(project, "web", "dist")); err != nil {
		t.Fatalf("default output location rejected: %v", err)
	}
	for _, output := range []string{
		project,
		filepath.Join(project, "public"),
		filepath.Join(project, "public", "dist"),
		filepath.Join(project, "web"),
	} {
		if err := validateOutputLocation(project, output); err == nil {
			t.Errorf("accepted output path overlapping project input %s", output)
		}
	}
}

func TestPackageScriptPreservesWasm(t *testing.T) {
	wasm := []byte("\x00asm\x01\x00\x00\x00")
	for i := 0; i < 1024; i++ {
		wasm = append(wasm, byte(i))
	}
	script, err := packageScript(wasm, "// unused\n globalThis.Go = class {};\n", brotli.DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(script, []byte{0xff, 0xfe}) || len(script)%2 != 0 {
		t.Fatal("script must remain UTF-16LE with a BOM")
	}
	units := make([]uint16, len(script)/2-1)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(script[2+i*2:])
	}
	js := string(utf16.Decode(units))
	if !strings.HasPrefix(js, "globalThis.Go=class{};;{let BrotliDecode=") || strings.Contains(js, "// unused") {
		t.Fatal("runtime was not compacted")
	}
	if !strings.HasSuffix(js, `");}`) {
		t.Fatal("unexpected bootstrap suffix")
	}
	end := len(js) - len(`");}`)
	start := strings.LastIndex(js[:end], `,"`) + 2
	sizeStart := strings.LastIndex(js[:start-2], "(") + 1
	size, err := strconv.Atoi(js[sizeStart : start-2])
	if err != nil {
		t.Fatal(err)
	}
	compressed := make([]byte, 0, size)
	var value uint32
	var bits uint
	for _, r := range js[start:end] {
		if r < 0x2800 || r > 0xa7ff {
			t.Fatalf("invalid packed code unit: %U", r)
		}
		value = value<<15 | uint32(r-0x2800)
		bits += 15
		for bits >= 8 && len(compressed) < size {
			bits -= 8
			compressed = append(compressed, byte(value>>bits))
		}
	}
	got, err := io.ReadAll(brotli.NewReader(bytes.NewReader(compressed)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, wasm) {
		t.Fatal("minification changed the packed WASM payload")
	}
}
