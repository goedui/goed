package bundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const magic = "GOED-INSTALL-v1!"
const footerSize = 16 + 8 + 8 + sha256.Size
const maxPayload = int64(2 << 30)

type Reader struct {
	file          *os.File
	zip           *zip.Reader
	Meta          Metadata
	installedSize uint64
}

// Append writes a ZIP and its footer after an already-written PE stub.
func Append(out *os.File, meta Metadata, app string, icon []byte) error {
	if err := meta.Validate(); err != nil {
		return err
	}
	offset, err := out.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	hash := sha256.New()
	z := zip.NewWriter(io.MultiWriter(out, hash))
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	entries := []struct {
		name   string
		source io.Reader
	}{{"publish.json", bytes.NewReader(data)}}
	source, err := os.Open(app)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	if info.Size() > maxPayload {
		return errors.New("应用过大")
	}
	entries = append(entries, struct {
		name   string
		source io.Reader
	}{meta.Executable, source})
	if meta.Icon != "" {
		entries = append(entries, struct {
			name   string
			source io.Reader
		}{"icon.ico", bytes.NewReader(icon)})
	}
	for _, entry := range entries {
		w, err := z.Create(entry.name)
		if err != nil {
			return err
		}
		if _, err = io.Copy(w, entry.source); err != nil {
			return err
		}
	}
	if err = z.Close(); err != nil {
		return err
	}
	end, err := out.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	footer := make([]byte, footerSize)
	copy(footer, magic)
	binary.LittleEndian.PutUint64(footer[16:], uint64(offset))
	binary.LittleEndian.PutUint64(footer[24:], uint64(end-offset))
	copy(footer[32:], hash.Sum(nil))
	_, err = out.Write(footer)
	return err
}

func Open(path string) (*Reader, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	r := &Reader{file: file}
	if err = r.read(); err != nil {
		file.Close()
		return nil, err
	}
	return r, nil
}
func (r *Reader) Close() error { return r.file.Close() }
func (r *Reader) read() error {
	info, err := r.file.Stat()
	if err != nil {
		return err
	}
	if info.Size() < footerSize {
		return errors.New("缺少安装包数据")
	}
	footer := make([]byte, footerSize)
	if _, err = r.file.ReadAt(footer, info.Size()-footerSize); err != nil {
		return err
	}
	if string(footer[:16]) != magic {
		return errors.New("安装包格式不正确")
	}
	offset, length := binary.LittleEndian.Uint64(footer[16:]), binary.LittleEndian.Uint64(footer[24:])
	if offset < 2 || length == 0 || length > uint64(maxPayload) || offset > uint64(info.Size()-footerSize) || length != uint64(info.Size()-footerSize)-offset {
		return errors.New("安装包数据边界无效")
	}
	hash := sha256.New()
	section := io.NewSectionReader(r.file, int64(offset), int64(length))
	if _, err = io.Copy(hash, section); err != nil {
		return err
	}
	if !bytes.Equal(hash.Sum(nil), footer[32:]) {
		return errors.New("安装包校验失败，文件可能已损坏")
	}
	r.zip, err = zip.NewReader(io.NewSectionReader(r.file, int64(offset), int64(length)), int64(length))
	if err != nil {
		return err
	}
	data, err := r.readEntry("publish.json", 8192)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &r.Meta); err != nil {
		return err
	}
	if err = r.Meta.Validate(); err != nil {
		return err
	}
	expected := map[string]bool{"publish.json": true, r.Meta.Executable: true}
	if r.Meta.Icon != "" {
		expected["icon.ico"] = true
	}
	var total, installed uint64
	for _, entry := range r.zip.File {
		if !expected[entry.Name] || !entry.Mode().IsRegular() {
			return fmt.Errorf("安装包含不允许的文件: %q", entry.Name)
		}
		delete(expected, entry.Name)
		total += entry.UncompressedSize64
		if entry.Name != "publish.json" {
			installed += entry.UncompressedSize64
		}
		if entry.UncompressedSize64 > uint64(maxPayload) || total > uint64(maxPayload) {
			return errors.New("解压数据过大")
		}
	}
	if len(expected) > 0 {
		return errors.New("安装包缺少必要文件")
	}
	r.installedSize = installed
	return nil
}

// InstalledSize returns the uncompressed byte size of files extracted to the target directory.
func (r *Reader) InstalledSize() uint64 { return r.installedSize }
func (r *Reader) readEntry(name string, limit int64) ([]byte, error) {
	for _, entry := range r.zip.File {
		if entry.Name == name {
			if entry.UncompressedSize64 > uint64(limit) {
				return nil, errors.New("资源过大")
			}
			source, err := entry.Open()
			if err != nil {
				return nil, err
			}
			defer source.Close()
			return io.ReadAll(io.LimitReader(source, limit+1))
		}
	}
	return nil, fmt.Errorf("缺少文件 %s", name)
}
func (r *Reader) Icon() ([]byte, error) {
	if r.Meta.Icon == "" {
		return nil, nil
	}
	return r.readEntry("icon.ico", 16<<20)
}

// Extract only writes into a newly created empty staging directory, never merges files.
func (r *Reader) Extract(dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(files) != 0 {
		return errors.New("临时安装目录必须为空")
	}
	for _, entry := range r.zip.File {
		if entry.Name == "publish.json" {
			continue
		}
		source, err := entry.Open()
		if err != nil {
			return err
		}
		target, err := os.OpenFile(filepath.Join(dir, entry.Name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
		if err != nil {
			source.Close()
			return err
		}
		_, copyErr := io.Copy(target, io.LimitReader(source, maxPayload+1))
		closeErr := target.Close()
		source.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
