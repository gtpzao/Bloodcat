// SPDX-License-Identifier: BSD-3-Clause
// Pinned Go dependency build metadata, no application policy.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"runtime/debug"
	"unsafe"
)

//export bc_abi_build_info
func bc_abi_build_info(out *C.uint8_t, cap C.uint64_t) C.int64_t {
	info, _ := debug.ReadBuildInfo()
	b, e := json.Marshal(info)
	if e != nil {
		return -1
	}
	if cap == 0 {
		return C.int64_t(len(b))
	}
	if out == nil || uint64(cap) < uint64(len(b)) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}
