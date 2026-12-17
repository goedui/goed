// Package bundle implements the versioned, checksummed payload appended to an installer.
package bundle

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

type Metadata struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	Publisher  string `json:"publisher"`
	ID         string `json:"id"`
	URL        string `json:"url,omitempty"`
	Icon       string `json:"icon,omitempty"`
	Executable string `json:"executable"`
}

func (m Metadata) Validate() error {
	for _, value := range []string{m.Name, m.Version, m.Publisher, m.ID} {
		if strings.TrimSpace(value) == "" || len(value) > 256 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return errors.New("名称、版本、发布者和 ID 必须是非空的单行文本（最多 256 字节）")
		}
	}
	if err := SafeName(m.Executable); err != nil {
		return fmt.Errorf("executable: %w", err)
	}
	if !strings.EqualFold(filepath.Ext(m.Executable), ".exe") {
		return errors.New("executable 必须以 .exe 结尾")
	}
	if m.Icon != "" && m.Icon != "icon.ico" {
		return errors.New("安装包图标名称无效")
	}
	return nil
}

// SafeName enforces Windows filename rules on every build host.
func SafeName(name string) error {
	if strings.TrimSpace(name) == "" || len(name) > 180 || name == "." || name == ".." || strings.TrimRight(name, " .") != name || strings.ContainsAny(name, `<>:"/\|?*`) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return errors.New("请输入有效文件名，不可含路径、特殊字符或末尾空格/句点")
	}
	base := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') {
		return errors.New("不可使用 Windows 保留文件名")
	}
	return nil
}
