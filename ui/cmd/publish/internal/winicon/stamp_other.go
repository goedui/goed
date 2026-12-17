//go:build !windows

package winicon

import "errors"

func Stamp(string, []byte) error { return errors.New("图标资源写入需要 Windows") }

func StampWithMeta(string, []byte, VersionInfo) error {
	return errors.New("图标与版本资源写入需要 Windows")
}
