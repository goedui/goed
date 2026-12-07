package ui

import (
	"context"

	"github.com/goedui/goed/ui/platform"
)

type RecordLocation = platform.RecordLocation
type LocalRecord = platform.LocalRecord

// OpenLocalRecord opens a desktop config record or a browser IndexedDB record.
func OpenLocalRecord(loc RecordLocation, done func(LocalRecord, error)) {
	platform.OpenLocalRecord(loc, done)
}

type FetchRequest = platform.FetchRequest
type FetchResponse = platform.FetchResponse

// Fetch is the required HTTP entry point for cross-platform applications.
// Web uses browser fetch with a streaming reader and AbortController; native
// builds use net/http. Run it in a goroutine, close Body, and post UI updates
// through a Dispatcher. Do not import net/http into Web code; see NETWORK.md.
func Fetch(ctx context.Context, r FetchRequest) (FetchResponse, error) {
	return platform.Fetch(ctx, r)
}

var ErrFileTooLarge = platform.ErrFileTooLarge
var ErrTooManyFiles = platform.ErrTooManyFiles

type SelectedFile = platform.SelectedFile

// OpenFileBytes reads a selected file up to limit bytes. An empty name with no error means cancel.
func OpenFileBytes(title, filter string, limit int, done func(name string, data []byte, err error)) {
	platform.OpenFileBytes(title, filter, limit, done)
}

// OpenFilesBytes reads at most maxFiles selections, each up to limit bytes.
// Cancellation returns no files or error; individual read errors stay on each file.
func OpenFilesBytes(title, filter string, limit, maxFiles int, done func([]SelectedFile, error)) {
	platform.OpenFilesBytes(title, filter, limit, maxFiles, done)
}

type FileSaveOptions = platform.FileSaveOptions

// SaveFileBytes offers a save dialog on desktop and downloads the file in a browser.
func SaveFileBytes(opts FileSaveOptions, data []byte) (bool, error) {
	return platform.SaveFileBytes(opts, data)
}
