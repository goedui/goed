// Build a goed UI application for the browser.
package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/andybalholm/brotli"
)

//go:embed index.html
var defaultHTML string

//go:embed boot.js
var bootJS string

// Decoder from google/brotli v1.2.0.
//
//go:embed brotli/decode.min.js
var decoderJS string

func main() {
	out := flag.String("o", "", "output directory (default: <project>/web/dist)")
	level := flag.Int("level", brotli.DefaultCompression, "brotli compression level, 0-11")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: build_web [-o output] [-level 0-11] [project-directory]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}
	if *level < brotli.BestSpeed || *level > brotli.BestCompression {
		fmt.Fprintf(os.Stderr, "invalid -level %d: must be between %d and %d\n",
			*level, brotli.BestSpeed, brotli.BestCompression)
		os.Exit(2)
	}
	quality := *level
	explicitLevel := false
	flag.Visit(func(f *flag.Flag) { explicitLevel = explicitLevel || f.Name == "level" })
	if !explicitLevel {
		quality = -1 // Use the project's compression setting, if present.
	}
	project := "."
	if flag.NArg() == 1 {
		project = flag.Arg(0)
	}
	if err := run(project, *out, quality); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(project, dist string, quality int) error {
	project, err := filepath.Abs(project)
	if err != nil {
		return err
	}
	if info, err := os.Stat(project); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("project must be a directory: %s", project)
	}
	if dist == "" {
		dist = filepath.Join(project, "web", "dist")
	}
	if err := validateOutputLocation(project, dist); err != nil {
		return err
	}
	config, err := readBuildConfig(project, quality)
	if err != nil {
		return err
	}
	quality = config.BrotliLevel
	if err := checkWebImports(project); err != nil {
		return err
	}
	entry, err := entryHTML(project)
	if err != nil {
		return err
	}

	wasmExec, err := findWasmExec(project)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", "goed-web-*.wasm")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return err
	}
	// Keep cold dependencies compact while allowing hot UI/JS bridge helpers to inline.
	build := buildApplication(project, tmp.Name())
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("compile WebAssembly: %w", err)
	}
	wasm, err := os.ReadFile(tmp.Name())
	if err != nil {
		return err
	}
	runtimeJS, err := os.ReadFile(wasmExec)
	if err != nil {
		return err
	}
	script, err := packageScript(wasm, string(runtimeJS), quality)
	if err != nil {
		return fmt.Errorf("package WebAssembly: %w", err)
	}
	files, err := webOutputFiles(project, entry, script)
	if err != nil {
		return err
	}
	total := 0
	for _, file := range files {
		total += len(file.Data)
	}
	if config.MaxBytes > 0 && total > config.MaxBytes {
		return fmt.Errorf("Web output is %d bytes, exceeding web/build.json maxBytes %d", total, config.MaxBytes)
	}
	if err := publishWebOutput(dist, files); err != nil {
		return err
	}
	fmt.Printf("brotli level: %d\n", quality)
	fmt.Printf("index.html: %d bytes\ngoed.js: %d bytes\n", len(entry), len(script))
	fmt.Printf("%s: %d bytes (%.2f MB)\n", dist, total, float64(total)/1000000)
	return nil
}

func buildApplication(project, output string) *exec.Cmd {
	build := exec.Command("go", "build", "-trimpath", "-gcflags=all=-l",
		"-gcflags=github.com/goedui/goed/ui/...=", "-gcflags=sync=",
		"-gcflags=syscall/js=", "-gcflags=unicode/utf8=", "-gcflags=strings=",
		"-ldflags=-s -w", "-o", output, ".")
	build.Dir = project
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	return build
}

func entryHTML(project string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(project, "web", "index.html"))
	if err == nil {
		return data, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	tmpl := template.Must(template.New("index").Parse(defaultHTML))
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, filepath.Base(project)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func packageScript(wasm []byte, runtimeJS string, quality int) ([]byte, error) {
	if !bytes.HasPrefix(wasm, []byte("\x00asm")) {
		return nil, errors.New("the project must build a WebAssembly executable (package main)")
	}
	var compressed bytes.Buffer
	zw := brotli.NewWriterLevel(&compressed, quality)
	if _, err := zw.Write(wasm); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}

	// Keep the ESM export private in a classic script that can load from file://.
	decoder, ok := strings.CutPrefix(decoderJS, "export ")
	if !ok {
		return nil, errors.New("unexpected Brotli decoder export")
	}
	runtimeJS, err := minifyJS(runtimeJS)
	if err != nil {
		return nil, fmt.Errorf("minify wasm_exec.js: %w", err)
	}
	boot, err := minifyJS(bootJS)
	if err != nil {
		return nil, fmt.Errorf("minify boot.js: %w", err)
	}
	header := runtimeJS + ";{" + strings.TrimSpace(decoder) + boot + fmt.Sprintf("(%d,\"", compressed.Len())
	// UTF-16 carries 15 bits per code unit without quotes or line breaks.
	script := make([]byte, 0, 2*((compressed.Len()*8+14)/15+len(header)+7))
	script = append(script, 0xff, 0xfe)
	script = appendUTF16LE(script, header)
	var value uint32
	var bits uint
	for _, b := range compressed.Bytes() {
		value = value<<8 | uint32(b)
		bits += 8
		if bits >= 15 {
			bits -= 15
			script = binary.LittleEndian.AppendUint16(script, 0x2800+uint16(value>>bits&0x7fff))
		}
	}
	if bits > 0 {
		script = binary.LittleEndian.AppendUint16(script, 0x2800+uint16(value<<(15-bits)&0x7fff))
	}
	return appendUTF16LE(script, "\");}"), nil
}

func appendUTF16LE(dst []byte, text string) []byte {
	for _, unit := range utf16.Encode([]rune(text)) {
		dst = binary.LittleEndian.AppendUint16(dst, unit)
	}
	return dst
}

func findWasmExec(project string) (string, error) {
	cmd := exec.Command("go", "env", "GOROOT")
	cmd.Dir = project
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	for _, base := range []string{"lib", "misc"} {
		path := filepath.Join(strings.TrimSpace(string(out)), base, "wasm", "wasm_exec.js")
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", errors.New("cannot find wasm_exec.js in GOROOT")
}
