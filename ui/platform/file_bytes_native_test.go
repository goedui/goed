//go:build !js || !wasm

package platform

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenFilesBytesKeepsReadableSelections(t *testing.T) {
	dir := t.TempDir()
	small, large := filepath.Join(dir, "small.txt"), filepath.Join(dir, "large.txt")
	for path, text := range map[string]string{small: "text", large: "too large"} {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	original := OpenFiles
	t.Cleanup(func() { OpenFiles = original })
	OpenFiles = func(title, filter string) ([]string, bool, error) {
		if title != "Attachments" || filter != "Text|*.txt" {
			t.Fatalf("dialog options: %q, %q", title, filter)
		}
		return []string{large, small, filepath.Join(dir, "missing.txt"), dir}, true, nil
	}
	calls := 0
	OpenFilesBytes("Attachments", "Text|*.txt", 4, 4, func(files []SelectedFile, err error) {
		calls++
		if err != nil || len(files) != 4 {
			t.Fatalf("selection: %+v, %v", files, err)
		}
		if files[0].Name != "large.txt" || files[0].Data != nil || !errors.Is(files[0].Err, ErrFileTooLarge) {
			t.Fatalf("oversize file: %+v", files[0])
		}
		if files[1].Name != "small.txt" || string(files[1].Data) != "text" || files[1].Err != nil {
			t.Fatalf("valid file at size limit: %+v", files[1])
		}
		if files[2].Name != "missing.txt" || !errors.Is(files[2].Err, os.ErrNotExist) {
			t.Fatalf("missing file: %+v", files[2])
		}
		if files[3].Err == nil || files[3].Data != nil {
			t.Fatalf("directory was read: %+v", files[3])
		}
	})
	if calls != 1 {
		t.Fatalf("callback called %d times", calls)
	}
}

func TestOpenFilesBytesSelectionOutcomes(t *testing.T) {
	original := OpenFiles
	t.Cleanup(func() { OpenFiles = original })
	dialogErr := errors.New("dialog failed")
	for _, tt := range []struct {
		name  string
		paths []string
		ok    bool
		err   error
		want  error
	}{
		{name: "cancelled"},
		{name: "dialog error", err: dialogErr, want: dialogErr},
		{name: "too many files", paths: []string{"one", "two"}, ok: true, want: ErrTooManyFiles},
	} {
		t.Run(tt.name, func(t *testing.T) {
			OpenFiles = func(string, string) ([]string, bool, error) { return tt.paths, tt.ok, tt.err }
			calls := 0
			OpenFilesBytes("", "", 4, 1, func(files []SelectedFile, err error) {
				calls++
				if len(files) != 0 || !errors.Is(err, tt.want) {
					t.Fatalf("selection: %+v, %v; want %v", files, err, tt.want)
				}
			})
			if calls != 1 {
				t.Fatalf("callback called %d times", calls)
			}
		})
	}
}
