//go:build js && wasm

package platform

import "syscall/js"

func OpenFileBytes(title, filter string, limit int, done func(name string, data []byte, err error)) {
	openBrowserFiles(limit, 1, false, func(files []SelectedFile, err error) {
		if len(files) == 0 {
			done("", nil, err)
			return
		}
		file := files[0]
		done(file.Name, file.Data, file.Err)
	})
}

func OpenFilesBytes(_, _ string, limit, maxFiles int, done func([]SelectedFile, error)) {
	openBrowserFiles(limit, maxFiles, true, done)
}

func openBrowserFiles(limit, maxFiles int, multiple bool, done func([]SelectedFile, error)) {
	doc := js.Global().Get("document")
	input := doc.Call("createElement", "input")
	input.Set("type", "file")
	input.Set("multiple", multiple)
	input.Set("hidden", true)
	doc.Get("body").Call("appendChild", input)

	var change, cancel js.Func
	cleanup := func() {
		input.Set("onchange", nil)
		input.Set("oncancel", nil)
		input.Call("remove")
		change.Release()
		cancel.Release()
	}
	change = js.FuncOf(func(js.Value, []js.Value) any {
		files := input.Get("files")
		if !files.Truthy() || files.Length() == 0 {
			cleanup()
			done(nil, nil)
			return nil
		}
		if files.Length() > maxFiles {
			cleanup()
			done(nil, ErrTooManyFiles)
			return nil
		}
		selected := make([]js.Value, files.Length())
		for i := range selected {
			selected[i] = files.Index(i)
		}
		cleanup()
		go func() {
			results := make([]SelectedFile, 0, len(selected))
			for _, file := range selected {
				data, err := readBrowserFile(file, limit)
				results = append(results, SelectedFile{Name: file.Get("name").String(), Data: data, Err: err})
			}
			done(results, nil)
		}()
		return nil
	})
	cancel = js.FuncOf(func(js.Value, []js.Value) any {
		cleanup()
		done(nil, nil)
		return nil
	})
	input.Set("onchange", change)
	input.Set("oncancel", cancel)
	input.Call("click")
}

func readBrowserFile(file js.Value, limit int) ([]byte, error) {
	if file.Get("size").Float() > float64(limit) {
		return nil, ErrFileTooLarge
	}
	buffer, err := awaitBrowser(file.Call("arrayBuffer"), "无法读取文件")
	if err != nil {
		return nil, err
	}
	if buffer.Get("byteLength").Float() > float64(limit) {
		return nil, ErrFileTooLarge
	}
	bytes := js.Global().Get("Uint8Array").New(buffer)
	data := make([]byte, bytes.Length())
	js.CopyBytesToGo(data, bytes)
	return data, nil
}

func SaveFileBytes(opts FileSaveOptions, data []byte) (bool, error) {
	_, ok, err := SaveBytes(opts.Name, opts.MIME, data)
	return ok, err
}
