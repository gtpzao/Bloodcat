// SPDX-License-Identifier: BSD-3-Clause
// Generic process metadata/path stat primitives. No environment mutation.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"os"
	"runtime"
	"unsafe"
)

//export bc_process_argv_context
func bc_process_argv_context(out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if out == nil || cap < 512 || cap > 8192 {
		return -1
	}
	exe, e := os.Executable()
	if e != nil {
		exe = ""
	}
	raw, e := json.Marshal(map[string]any{"android": runtime.GOOS == "android", "termux_env": os.Getenv("TERMUX_VERSION") != "", "executable": exe})
	if e != nil || uint64(len(raw)) > uint64(cap) {
		return -1
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}

//export bc_path_regular
func bc_path_regular(p *C.uint8_t, n C.uint64_t) C.int32_t {
	if p == nil || n == 0 || n > 4096 {
		return 0
	}
	path := string(unsafe.Slice((*byte)(unsafe.Pointer(p)), int(n)))
	fi, e := os.Stat(path)
	if e != nil || !fi.Mode().IsRegular() {
		return 0
	}
	return 1
}
