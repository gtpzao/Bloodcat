// SPDX-License-Identifier: BSD-3-Clause
// Generic inherited-stdio subprocess primitive and full exit status adapter.
// No SSH protocol or argument-selection logic here.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"unsafe"
)

//export bc_spawn_inherit
func bc_spawn_inherit(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || n == 0 || n > 65536 || out == nil || cap < 512 || cap > 8192 {
		return -1
	}
	var req struct {
		Path string
		Args []string
	}
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &req) != nil || req.Path == "" {
		return -1
	}
	cmd := exec.Command(req.Path, req.Args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	e := cmd.Run()
	var msg string
	var code int
	started := true
	var ee *exec.ExitError
	if errors.As(e, &ee) {
		code = ee.ExitCode()
	} else if e != nil {
		started = false
		msg = e.Error()
	}
	raw, e := json.Marshal(map[string]any{"started": started, "code": code, "error": msg})
	if e != nil || uint64(len(raw)) > uint64(cap) {
		return -1
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}

//export bc_process_exit_full
func bc_process_exit_full(code C.int64_t) { os.Exit(int(code)) }
