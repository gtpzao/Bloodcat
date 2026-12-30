// SPDX-License-Identifier: BSD-3-Clause
// Narrow platform lookup/probe for the existing system scp dependency.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"time"
	"unsafe"
)

//export bc_scp_probe
func bc_scp_probe(out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || out == nil || cap < 512 || cap > 65536 {
		return -1
	}
	exe, e := os.Executable()
	var path, text, errstr string
	if e != nil {
		errstr = e.Error()
	} else if path, e = exec.LookPath("scp"); e != nil {
		errstr = "no scp found in $PATH: " + e.Error()
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		b, _ := exec.CommandContext(ctx, path, "-s", "--").CombinedOutput()
		cancel()
		text = string(b)
	}
	b, e := json.Marshal(map[string]string{"exe": exe, "path": path, "output": text, "error": errstr})
	if e != nil || uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}
