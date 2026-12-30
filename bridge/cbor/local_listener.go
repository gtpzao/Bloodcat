// SPDX-License-Identifier: BSD-3-Clause
// OS-only listener and signal adapter. Explicitly restricted to the test namespace.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var localListeners = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*net.TCPListener
}{entries: make(map[uint64]*net.TCPListener)}

//export bc_local_listener_open
func bc_local_listener_open(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 256 || out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	addr := string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	ap, err := netip.ParseAddrPort(addr)
	var bind *net.TCPAddr
	if !releaseRuntimeEnabled() && (err != nil || !(ap.Addr().IsLoopback() || ap.Addr().IsUnspecified())) {
		return -1
	}
	if err==nil {bind=net.TCPAddrFromAddrPort(ap)} else {bind,err=net.ResolveTCPAddr("tcp",addr);if err!=nil{return -1}}
	var id uint64
	var actual, msg string
	ln, e := net.ListenTCP("tcp", bind)
	if e != nil {
		msg = e.Error()
	} else {
		localListeners.Lock()
		localListeners.next++
		id = localListeners.next
		localListeners.entries[id] = ln
		localListeners.Unlock()
		actual = ln.Addr().String()
	}
	b, _ := json.Marshal(map[string]any{"handle": id, "address": actual, "error": msg})
	if uint64(len(b)) > uint64(cap) {
		if id != 0 {
			bc_local_listener_close(C.uint64_t(id))
		}
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}

//export bc_local_listener_accept
func bc_local_listener_accept(id C.uint64_t, ms C.int32_t) C.int64_t {
	if !runtimeEngineContext() || ms < 1 || ms > 500 {
		return -1
	}
	localListeners.Lock()
	ln := localListeners.entries[uint64(id)]
	localListeners.Unlock()
	if ln == nil {
		return -1
	}
	ln.SetDeadline(time.Now().Add(time.Duration(ms) * time.Millisecond))
	c, e := ln.AcceptTCP()
	if e != nil {
		if ne, ok := e.(net.Error); ok && ne.Timeout() {
			return 0
		}
		return -1
	}
	h := registerConn(c)
	if h == 0 {
		c.Close()
		return -1
	}
	return C.int64_t(h)
}

//export bc_local_listener_close
func bc_local_listener_close(id C.uint64_t) C.int32_t {
	localListeners.Lock()
	ln := localListeners.entries[uint64(id)]
	delete(localListeners.entries, uint64(id))
	localListeners.Unlock()
	if ln == nil {
		return -1
	}
	if ln.Close() != nil {
		return -2
	}
	return 0
}

//export bc_cli_signal_context
func bc_cli_signal_context() C.uint64_t {
	if !runtimeEngineContext() {
		return 0
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	ioContexts.Lock()
	ioContexts.next++
	h := ioContexts.next
	ioContexts.entries[h] = ioContextEntry{ctx, cancel}
	ioContexts.Unlock()
	return C.uint64_t(h)
}
