//go:build !windows

package install

import "errors"

func CreateLinks(string, string, string, string, bool, bool) (func(), error) {
	return nil, errors.New("快捷方式需要 Windows")
}
