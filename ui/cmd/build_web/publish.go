package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type webFile struct {
	Name string
	Data []byte
}

func webOutputFiles(project string, entry, script []byte) ([]webFile, error) {
	files := []webFile{{Name: "index.html", Data: entry}, {Name: "goed.js", Data: script}}
	public := filepath.Join(project, "public")
	info, err := os.Lstat(public)
	if errors.Is(err, fs.ErrNotExist) {
		return files, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("public assets must be a directory without symlinks: %s", public)
	}

	reserved := map[string]bool{"index.html": true, "goed.js": true}
	seen := map[string]bool{"index.html": true, "goed.js": true}
	err = filepath.WalkDir(public, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == public {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("public asset symlinks are not supported: %s", path)
		}
		if entry.IsDir() {
			return nil
		}
		fileInfo, err := entry.Info()
		if err != nil {
			return err
		}
		if !fileInfo.Mode().IsRegular() {
			return fmt.Errorf("public asset is not a regular file: %s", path)
		}
		relative, err := filepath.Rel(public, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(relative)
		key := strings.ToLower(name)
		if reserved[key] {
			return fmt.Errorf("public asset collides with generated file: %s", name)
		}
		if seen[key] {
			return fmt.Errorf("public assets contain a case-insensitive path collision: %s", name)
		}
		seen[key] = true
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files = append(files, webFile{Name: name, Data: data})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

func validateOutputLocation(project, dist string) error {
	dist, err := filepath.Abs(dist)
	if err != nil {
		return err
	}
	project, err = filepath.Abs(project)
	if err != nil {
		return err
	}
	if pathContains(dist, project) {
		return fmt.Errorf("Web output directory cannot contain project input %s", project)
	}
	public := filepath.Join(project, "public")
	if pathContains(dist, public) || pathContains(public, dist) {
		return fmt.Errorf("Web output directory cannot overlap public assets %s", public)
	}
	web := filepath.Join(project, "web")
	if pathContains(dist, web) {
		return fmt.Errorf("Web output directory cannot contain Web build inputs %s", web)
	}
	return nil
}

func pathContains(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return relative == "." || relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func publishWebOutput(dist string, files []webFile) error {
	for _, file := range files {
		if err := validateWebPath(file.Name); err != nil {
			return err
		}
	}

	dist, err := filepath.Abs(dist)
	if err != nil {
		return err
	}
	parent := filepath.Dir(dist)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".goed-web-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, file := range files {
		path := filepath.Join(stage, filepath.FromSlash(file.Name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(path, file.Data, 0644); err != nil {
			return err
		}
	}

	info, err := os.Lstat(dist)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if exists && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
		return fmt.Errorf("Web output must be a regular directory: %s", dist)
	}
	backup := ""
	if exists {
		backup, err = os.MkdirTemp(parent, ".goed-web-backup-")
		if err != nil {
			return err
		}
		if err := os.Remove(backup); err != nil {
			return err
		}
		if err := os.Rename(dist, backup); err != nil {
			return err
		}
	}
	if err := os.Rename(stage, dist); err != nil {
		if exists {
			if restoreErr := os.Rename(backup, dist); restoreErr != nil {
				return errors.Join(err, fmt.Errorf("restore previous Web output: %w", restoreErr))
			}
		}
		return err
	}
	if exists {
		_ = os.RemoveAll(backup)
	}
	return nil
}

func validateWebPath(name string) error {
	path := filepath.FromSlash(name)
	clean := filepath.Clean(path)
	if name == "" || filepath.IsAbs(path) || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("invalid Web output path %q", name)
	}
	return nil
}
