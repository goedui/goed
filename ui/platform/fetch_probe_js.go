//go:build js && wasm && webprobe

package platform

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"syscall/js"
	"time"
)

// RunFetchProbe uses /fetch-probe/data and /fetch-probe/slow on the probe server.
func RunFetchProbe() {
	var lines []string
	check := func(name string, ok bool) {
		mark := "PASS"
		if !ok {
			mark = "FAIL"
		}
		lines = append(lines, mark+" "+name)
	}
	base := js.Global().Get("location").Get("origin").String()
	want := bytes.Repeat([]byte("0123456789中文🙂"), 32768)
	resp, err := Fetch(context.Background(), FetchRequest{URL: base + "/fetch-probe/data", Method: "GET"})
	if err != nil {
		check(fmt.Sprint(err), false)
	} else {
		var got []byte
		buf := make([]byte, 137)
		for {
			n, readErr := resp.Body.Read(buf)
			got = append(got, buf[:n]...)
			if readErr != nil {
				check("small reads across browser chunks", readErr == io.EOF && bytes.Equal(got, want))
				break
			}
		}
		check("repeated EOF", func() bool { _, e := resp.Body.Read(buf); return e == io.EOF }())
		check("idempotent Close", resp.Body.Close() == nil && resp.Body.Close() == nil)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	resp, err = Fetch(ctx, FetchRequest{URL: base + "/fetch-probe/slow", Method: "GET"})
	if err == nil {
		_, err = io.ReadAll(resp.Body)
		resp.Body.Close()
	}
	check("cancel blocked stream read", err != nil && ctx.Err() != nil)
	cancel()
	resp, err = Fetch(context.Background(), FetchRequest{URL: base + "/fetch-probe/slow", Method: "GET"})
	if err == nil {
		go func() { time.Sleep(50 * time.Millisecond); resp.Body.Close() }()
		_, err = io.ReadAll(resp.Body)
		check("close during pending read", err == nil)
	} else {
		check("close during pending read", false)
	}
	el := js.Global().Get("document").Call("createElement", "pre")
	el.Set("id", "fetch-probe")
	el.Set("textContent", strings.Join(lines, "\n"))
	js.Global().Get("document").Get("body").Call("appendChild", el)
}
