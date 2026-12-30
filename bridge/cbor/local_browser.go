// SPDX-License-Identifier: BSD-3-Clause
// Retained browser dependency; local test namespace only, HTTP loopback URL only.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"github.com/toqueteos/webbrowser"
	"net/netip"
	"net/url"
	"unsafe"
)

//export bc_local_browser_open
func bc_local_browser_open(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 512 || out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	text := string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	u, e := url.Parse(text)
	if e != nil || u.Scheme != "http" || u.User != nil || u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return -1
	}
	ap, e := netip.ParseAddrPort(u.Host)
	if e != nil || (!releaseRuntimeEnabled() && !ap.Addr().IsLoopback()) || ap.Port() == 0 {
		return -1
	}
	msg := ""
	if e := webbrowser.Open(text); e != nil {
		msg = e.Error()
	}
	if uint64(len(msg)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(msg)), msg)
	return C.int64_t(len(msg))
}
