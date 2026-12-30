//go:build js && wasm

// SPDX-License-Identifier: BSD-3-Clause
package main

import (
	"errors"
	"net"
	"runtime"
	"strconv"
	"strings"
	"syscall/js"
	"testing"
	"time"
)

type payloadConn struct {
	net.Conn
	err     error
	unblock chan struct{}
	freed   chan bool
}

func (c *payloadConn) Write(b []byte) (int, error) {
	runtime.AddCleanup(&b[0], func(ch chan bool) { ch <- true }, c.freed)
	<-c.unblock
	if c.err != nil {
		return 0, c.err
	}
	return len(b), nil
}
func TestWriteFreesPayload(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
	}{{"ok", nil}, {"error", errors.New("write failed")}} {
		t.Run(tt.name, func(t *testing.T) {
			c := &payloadConn{err: tt.err, unblock: make(chan struct{}), freed: make(chan bool, 1)}
			id := browserConnRegister(c)
			obj := js.Global().Get("Object").New()
			registerBrowserTransport(obj)
			promise := obj.Call("write", id, strings.Repeat("ab", 64<<10))
			close(c.unblock)
			done := make(chan bool, 1)
			then := js.FuncOf(func(_ js.Value, a []js.Value) any { done <- a[0].Get("error").Type() == js.TypeUndefined; return nil })
			defer then.Release()
			promise.Call("then", then)
			select {
			case ok := <-done:
				if ok != (tt.err == nil) {
					t.Fatal("unexpected write settlement")
				}
			case <-time.After(time.Second):
				t.Fatal("write Promise timed out")
			}
			collected := false
			for range 10 {
				runtime.GC()
				select {
				case <-c.freed:
					collected = true
				case <-time.After(10 * time.Millisecond):
				}
				if collected {
					break
				}
			}
			if !collected {
				t.Error("written payload still reachable after Promise settled")
			}
			n, _ := strconv.ParseUint(id, 10, 64)
			browserConns.Lock()
			delete(browserConns.items, n)
			browserConns.Unlock()
		})
	}
}
