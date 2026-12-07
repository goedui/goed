# 应用网络请求约定

所有新应用的跨平台 HTTP 请求统一通过 `github.com/goedui/goed/ui` 的 `ui.Fetch`。不在应用公共代码中使用 Go `net/http`，也不直接操作 `syscall/js` 发送请求。

- Web (`js && wasm`)：框架调用浏览器 `fetch`，使用 `ReadableStream` 逐段读取响应，使用 `AbortController` 响应 context 取消和超时。浏览器按自身规则处理 CORS。
- 原生：框架使用 Go `net/http`。
- 请求体、状态码和流式响应使用同一套 `FetchRequest` / `FetchResponse` 接口。非 2xx 状态码由应用检查，响应体由应用关闭。
- 原生确实需要定制 HTTP 客户端时，代码必须放在 `//go:build !js || !wasm` 文件中，Web 对应实现仍使用 `ui.Fetch`。

`go run ./ui/cmd/build_web <应用>` 在编译前检查实际 `js/wasm` 依赖图。应用或第三方依赖引入 `net/http` 时构建失败，并列出引入者。仅为了 HTTP 常量而导入也会把 Go HTTP 初始化代码带进 WASM，应直接判断状态码或定义应用常量。

```go
go func() {
    ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
    defer cancel()
    response, err := ui.Fetch(ctx, ui.FetchRequest{
        Method: "GET",
        URL: "https://example.com/stations.json",
        Headers: map[string]string{"Accept": "application/json"},
    })
    if err != nil {
        // Post the error to the UI dispatcher.
        return
    }
    defer response.Body.Close()
    if response.Status < 200 || response.Status >= 300 {
        return
    }
    // Read the body (or process its stream) off the UI thread.
    // Apply state changes through ui.NewUIDispatcher().Post(...).
}()
```

不要在浏览器事件回调中同步等待请求；启动 goroutine 后立即返回。组件卸载时取消尚未完成的请求，投递回 UI 的回调也应检查组件是否已经关闭。首字测速应等待第一个非空文本片段，不能以响应头或角色事件作为结束时间。

应用可在 `web/build.json` 设置 `brotliLevel` (0–11) 和 `maxBytes` (生成的 `index.html` 与 `goed.js` 总字节数上限)。显式 `-level` 覆盖项目压缩等级。没有配置的应用沿用默认等级，所有应用仍执行网络依赖检查。

Web 绘制、缓存、内存和构建优化的通用约定见 [PERFORMANCE.md](PERFORMANCE.md)。
