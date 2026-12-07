//go:build js && wasm

package platform

import (
	"errors"
	"syscall/js"
)

const objectStore = "records"

type browserRecord struct {
	db  js.Value
	key string
}

func OpenLocalRecord(loc RecordLocation, done func(LocalRecord, error)) {
	var request js.Value
	if err := tryDB(func() {
		request = js.Global().Get("indexedDB").Call("open", loc.Database, 1)
	}); err != nil {
		done(nil, err)
		return
	}
	upgrade := js.FuncOf(func(js.Value, []js.Value) any {
		request.Get("result").Call("createObjectStore", objectStore)
		return nil
	})
	request.Set("onupgradeneeded", upgrade)
	dbResult(request, "onsuccess", "onerror", func(err error) {
		request.Set("onupgradeneeded", nil)
		upgrade.Release()
		if err != nil {
			done(nil, err)
			return
		}
		done(browserRecord{db: request.Get("result"), key: loc.Key}, nil)
	})
}

func (s browserRecord) Read(done func(value string, exists bool, err error)) {
	var request js.Value
	if err := tryDB(func() {
		request = s.db.Call("transaction", objectStore).Call("objectStore", objectStore).Call("get", s.key)
	}); err != nil {
		done("", false, err)
		return
	}
	dbResult(request, "onsuccess", "onerror", func(err error) {
		if err != nil {
			done("", false, err)
			return
		}
		value := request.Get("result")
		switch value.Type() {
		case js.TypeString:
			done(value.String(), true, nil)
		case js.TypeUndefined:
			done("", false, nil)
		default:
			done("", false, errors.New("unexpected IndexedDB record type"))
		}
	})
}

// Write reports success only after the transaction commits.
func (s browserRecord) Write(value string, done func(error)) {
	var tx js.Value
	if err := tryDB(func() {
		tx = s.db.Call("transaction", objectStore, "readwrite")
		tx.Call("objectStore", objectStore).Call("put", value, s.key)
	}); err != nil {
		done(err)
		return
	}
	dbResult(tx, "oncomplete", "onabort", done)
}

func dbResult(target js.Value, success, failure string, done func(error)) {
	var ok, fail js.Func
	finish := func(err error) {
		target.Set(success, nil)
		target.Set(failure, nil)
		ok.Release()
		fail.Release()
		done(err)
	}
	ok = js.FuncOf(func(js.Value, []js.Value) any { finish(nil); return nil })
	fail = js.FuncOf(func(js.Value, []js.Value) any {
		message := "IndexedDB transaction failed"
		if err := target.Get("error"); err.Truthy() {
			message = err.Get("message").String()
		}
		finish(errors.New(message))
		return nil
	})
	target.Set(success, ok)
	target.Set(failure, fail)
}

func tryDB(f func()) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if thrown, ok := v.(js.Error); ok {
				err = thrown
			} else {
				panic(v)
			}
		}
	}()
	if !js.Global().Get("indexedDB").Truthy() {
		return errors.New("IndexedDB is unavailable")
	}
	f()
	return nil
}
