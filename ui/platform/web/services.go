//go:build js && wasm

package web

import (
	"errors"
	"syscall/js"
	"time"
)

// clipCache 是剪贴板的本地副本：ClipboardGet 是同步签名，而浏览器里读剪贴板全是
// Promise，两者对不上。凡是能同步拿到内容的时机（paste 事件、我们自己写进去的）
// 就更新缓存，读取方拿到的是「最近一次见到或写过的内容」；真正的读路径是 paste
// 事件（见 onPaste），缓存只给还走 ClipboardGet 的调用方兜底。
var (
	clipCache    string
	pendingCopy  string
	copyResolved = js.FuncOf(func(js.Value, []js.Value) any { return nil })
	copyRejected = js.FuncOf(func(js.Value, []js.Value) any {
		legacyCopy(pendingCopy)
		return nil
	})
)

// ClipboardText 读剪贴板文本（本地缓存）。实现 platform.ClipboardGet。
func ClipboardText() string { return clipCache }

// SetClipboardText 写剪贴板文本。实现 platform.ClipboardSet。
func SetClipboardText(text string) {
	clipCache = text
	pendingCopy = text
	nav := js.Global().Get("navigator")
	if !nav.Truthy() {
		return
	}
	cb := nav.Get("clipboard")
	if !cb.Truthy() {
		legacyCopy(text)
		return
	}
	// writeText 在「非安全上下文」或文档没焦点时会 reject，退回 execCommand('copy')。
	// 两个 js.Func 都是包级预建的：每次调用新建一个会一路泄漏 JS 函数对象。
	cb.Call("writeText", text).Call("then", copyResolved, copyRejected)
}

// legacyCopy 用一次临时 textarea + execCommand('copy') 兜底。
func legacyCopy(text string) {
	doc := js.Global().Get("document")
	if !doc.Truthy() || text == "" {
		return
	}
	ta := doc.Call("createElement", "textarea")
	ta.Set("value", text)
	st := ta.Get("style")
	st.Set("position", "fixed")
	st.Set("left", "-9999px")
	st.Set("top", "0px")
	doc.Get("body").Call("appendChild", ta)
	ta.Call("select")
	doc.Call("execCommand", "copy")
	ta.Call("remove")
}

// SetDocumentTitle 更新浏览器标签页标题。实现 platform.SetWindowTitle。
func SetDocumentTitle(title string) {
	if title == "" {
		return
	}
	doc := js.Global().Get("document")
	if doc.Truthy() {
		doc.Set("title", title)
	}
}

// DownloadBytes 触发一次浏览器下载，实现 platform.SaveBytes（web 下「不弹对话框直接
// 保存」的那条路）。
//
// 用 <a download> 而不是 File System Access API（showSaveFilePicker）：后者只有
// Chromium 系有，而且每次都要用户手势。mime 写进 Blob 类型（浏览器据此决定「打开还是
// 下载」以及关联程序），name 作文件名；同源 blob 不受 <a download> 的跨域限制。
func DownloadBytes(name, mime string, data []byte) error {
	if len(data) == 0 {
		return errors.New("web: 没有要保存的内容")
	}
	doc := js.Global().Get("document")
	if !doc.Truthy() {
		return errors.New("web: 页面里没有 document")
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	if name == "" {
		name = "download"
	}

	// []byte → Uint8Array → Blob。CopyBytesToJS 直接把 Go 的切片拷进 JS 堆，
	// 不用先转成字符串（图片二进制走字符串会经历一次 UTF-8 编解码，体积和内容
	// 都可能出问题）。
	u8 := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(u8, data)

	opts := js.Global().Get("Object").New()
	opts.Set("type", mime)
	blob := js.Global().Get("Blob").New(js.Global().Get("Array").Call("of", u8), opts)

	url := js.Global().Get("URL").Call("createObjectURL", blob)

	a := doc.Call("createElement", "a")
	a.Set("href", url)
	a.Set("download", name)
	a.Get("style").Set("display", "none")
	doc.Get("body").Call("appendChild", a)
	a.Call("click")
	a.Call("remove")

	// 不能立刻 revoke：下载是异步起步的，同任务里把 blob 收掉会让下载拿不到数据
	// （Firefox 上稳定复现）。等一秒再释放。
	go func() {
		time.Sleep(time.Second)
		js.Global().Get("URL").Call("revokeObjectURL", url)
	}()
	return nil
}
