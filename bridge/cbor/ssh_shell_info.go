// SPDX-License-Identifier: BSD-3-Clause
// Platform metadata for authorized isolated shell tests; no shell process here.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"os"
	"os/user"
	"runtime"
	"unsafe"
)

//export bc_ssh_shell_info
func bc_ssh_shell_info(out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || out == nil || cap < 512 || cap > 65536 {
		return -1
	}
	var home string
	var e error
	if releaseRuntimeEnabled() {
		home, e = os.UserHomeDir()
	} else {
		home, e = rootedFixturePath(os.Getenv("BLOODCAT_TEST_SHELL_HOME"))
	}
	if e != nil {
		return -1
	}
	u, e := user.Current()
	if e != nil {
		return -1
	}
	v := platformSSHShellMetadata()
	v["Home"] = home
	v["User"] = u.Username
	v["UID"] = u.Uid
	v["Windows"] = runtime.GOOS == "windows"
	v["Darwin"] = runtime.GOOS == "darwin"
	b, e := json.Marshal(v)
	if e != nil || uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}

//export bc_ssh_platform_fixture_info
func bc_ssh_platform_fixture_info(out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if runtime.GOOS != "windows" || os.Getenv("BLOODCAT_TEST_PTY") != "1" || out == nil || cap < 512 || cap > 65536 {
		return -1
	}
	v := platformSSHShellMetadata()
	b, e := json.Marshal(v)
	if e != nil || uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}
