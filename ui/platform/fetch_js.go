//go:build js && wasm

package platform

import (
	"context"
	"errors"
	"io"
	"strings"
	"syscall/js"
)

func Fetch(ctx context.Context, r FetchRequest) (FetchResponse, error) {
	if err := ctx.Err(); err != nil {
		return FetchResponse{}, err
	}
	controller := js.Global().Get("AbortController").New()
	abort := func() { controller.Call("abort") }
	stop := context.AfterFunc(ctx, abort)
	release := func() {
		if stop() {
			abort()
		}
	}
	headers := make(map[string]any)
	for name, value := range r.Headers {
		if !strings.EqualFold(name, "User-Agent") {
			headers[name] = value
		}
	}
	options := map[string]any{"method": r.Method, "headers": headers, "signal": controller.Get("signal")}
	if r.Body != nil {
		data := js.Global().Get("Uint8Array").New(len(r.Body))
		js.CopyBytesToJS(data, r.Body)
		options["body"] = data
	}
	response, err := awaitBrowser(js.Global().Call("fetch", r.URL, options), "浏览器无法连接服务，请检查网络与跨域设置")
	if err != nil {
		if e := ctx.Err(); e != nil {
			err = e
		}
		release()
		return FetchResponse{}, err
	}
	body := &fetchBody{ctx: ctx, release: release}
	if stream := response.Get("body"); stream.Truthy() {
		body.reader = stream.Call("getReader")
	}
	var contentType string
	if header := response.Get("headers").Call("get", "content-type"); header.Type() == js.TypeString {
		contentType = header.String()
	}
	return FetchResponse{Status: response.Get("status").Int(), ContentType: contentType, Body: body}, nil
}

type fetchBody struct {
	ctx     context.Context
	reader  js.Value
	chunk   js.Value
	offset  int
	done    bool
	reading bool
	release func()
}

func (b *fetchBody) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if b.done || !b.reader.Truthy() {
		return 0, io.EOF
	}
	for !b.chunk.Truthy() || b.offset == b.chunk.Length() {
		b.chunk = js.Undefined()
		b.offset = 0
		b.reading = true
		result, err := awaitBrowser(b.reader.Call("read"), "读取响应失败")
		b.reading = false
		if b.done {
			b.releaseReader()
			return 0, io.EOF
		}
		if err != nil {
			if e := b.ctx.Err(); e != nil {
				err = e
			}
			b.Close()
			return 0, err
		}
		if result.Get("done").Bool() {
			b.Close()
			return 0, io.EOF
		}
		b.chunk = result.Get("value")
	}
	n := min(len(p), b.chunk.Length()-b.offset)
	view := b.chunk
	if b.offset != 0 || n != b.chunk.Length() {
		view = b.chunk.Call("subarray", b.offset, b.offset+n)
	}
	js.CopyBytesToGo(p[:n], view)
	b.offset += n
	if b.offset == b.chunk.Length() {
		b.chunk = js.Undefined()
		b.offset = 0
	}
	return n, nil
}

func (b *fetchBody) Close() error {
	b.release()
	b.chunk = js.Undefined()
	b.done = true
	b.releaseReader()
	return nil
}

func (b *fetchBody) releaseReader() {
	if !b.reading && b.reader.Truthy() {
		b.reader.Call("releaseLock")
		b.reader = js.Undefined()
	}
}

// Call from a goroutine so a JS event callback can return before the promise settles.
func awaitBrowser(promise js.Value, message string) (js.Value, error) {
	type outcome struct {
		value js.Value
		err   error
	}
	done := make(chan outcome, 1)
	ok := js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- outcome{value: args[0]}
		return nil
	})
	fail := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if arg := args[0]; arg.Type() == js.TypeObject && arg.Get("message").Type() == js.TypeString {
			message += ": " + arg.Get("message").String()
		}
		done <- outcome{err: errors.New(message)}
		return nil
	})
	defer ok.Release()
	defer fail.Release()
	promise.Call("then", ok, fail)
	result := <-done
	return result.value, result.err
}
