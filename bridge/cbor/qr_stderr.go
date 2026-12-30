//go:build !bloodcat_core

// SPDX-License-Identifier: BSD-3-Clause
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"os"
	"tailscale.com/util/qrcodes"
	"unsafe"
)

//export bc_fixture_qr_stderr
func bc_fixture_qr_stderr(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 4096 || out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	text := string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	_, e := qrcodes.Fprintln(os.Stderr, qrcodes.FormatAuto, text)
	if e == nil {
		return 0
	}
	msg := e.Error()
	if uint64(len(msg)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(msg)), msg)
	return C.int64_t(len(msg))
}
