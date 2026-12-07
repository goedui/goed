package platform

import "errors"

var ErrFileTooLarge = errors.New("file exceeds size limit")
var ErrTooManyFiles = errors.New("selection exceeds file count limit")

// SelectedFile holds one selection; Err only applies to that file.
type SelectedFile struct {
	Name string
	Data []byte
	Err  error
}

type FileSaveOptions struct {
	Title, Name, Filter, Extension, MIME string
}
