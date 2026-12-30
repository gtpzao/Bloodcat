// SPDX-License-Identifier: BSD-3-Clause
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"log"
	"sync/atomic"
	"unsafe"
)

var runtimeVerbose atomic.Bool

func runtimeLogf(format string, args ...any) {
	if runtimeVerbose.Load() {
		log.Printf(format, args...)
	}
}

//export bc_runtime_verbose
func bc_runtime_verbose(on C.int32_t) C.int32_t {
	if !runtimeEngineContext() {
		return -1
	}
	runtimeVerbose.Store(on != 0)
	return 0
}

//export bc_cli_log_line
func bc_cli_log_line(in *C.uint8_t, n C.uint64_t) C.int32_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 8192 {
		return -1
	}
	log.Print(string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n))))
	return 0
}
