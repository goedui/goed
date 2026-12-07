//go:build !js || !wasm

package platform

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

func OpenFileBytes(title, filter string, limit int, done func(name string, data []byte, err error)) {
	path, ok, err := OpenFile(title, filter)
	if err != nil || !ok {
		done("", nil, err)
		return
	}
	data, err := readFileBytes(path, limit)
	done(filepath.Base(path), data, err)
}

func OpenFilesBytes(title, filter string, limit, maxFiles int, done func([]SelectedFile, error)) {
	paths, ok, err := OpenFiles(title, filter)
	if err != nil || !ok {
		done(nil, err)
		return
	}
	if len(paths) > maxFiles {
		done(nil, ErrTooManyFiles)
		return
	}
	files := make([]SelectedFile, 0, len(paths))
	for _, path := range paths {
		data, err := readFileBytes(path, limit)
		files = append(files, SelectedFile{Name: filepath.Base(path), Data: data, Err: err})
	}
	done(files, nil)
}

func readFileBytes(path string, limit int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	if info.Size() > int64(limit) {
		return nil, ErrFileTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if len(data) > limit {
		return nil, ErrFileTooLarge
	}
	return data, err
}

func SaveFileBytes(opts FileSaveOptions, data []byte) (bool, error) {
	path, ok, err := SaveFile(opts.Title, opts.Name, opts.Filter, opts.Extension)
	if err != nil || !ok {
		return false, err
	}
	err = os.WriteFile(path, data, 0600)
	return err == nil, err
}
