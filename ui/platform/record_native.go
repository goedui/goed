//go:build !js || !wasm

package platform

import (
	"errors"
	"os"
	"path/filepath"
)

func OpenLocalRecord(loc RecordLocation, done func(LocalRecord, error)) {
	path := os.Getenv(loc.PathEnv)
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			done(nil, err)
			return
		}
		path = filepath.Join(dir, filepath.FromSlash(loc.ConfigPath))
	}
	done(fileRecord(path), nil)
}

type fileRecord string

func (r fileRecord) Read(done func(string, bool, error)) {
	data, err := os.ReadFile(string(r))
	if errors.Is(err, os.ErrNotExist) {
		done("", false, nil)
		return
	}
	done(string(data), err == nil, err)
}

func (r fileRecord) Write(value string, done func(error)) {
	done(writeRecord(string(r), value))
}

func writeRecord(path, value string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Write beside the destination so a failed save preserves the previous record.
	f, err := os.CreateTemp(dir, ".record-*.tmp")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.WriteString(value); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
