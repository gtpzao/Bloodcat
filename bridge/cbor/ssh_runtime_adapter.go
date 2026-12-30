// SPDX-License-Identifier: BSD-3-Clause
// Narrow dependency operations: SSH binary lookup and none-auth handshake.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	gossh "golang.org/x/crypto/ssh"
	"os"
	"os/exec"
	"os/user"
	"time"
	"unsafe"
)

//export bc_ssh_binary
func bc_ssh_binary(out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || out == nil || cap < 512 || cap > 65536 {
		return -1
	}
	exe, e := os.Executable()
	path, errstr := "", ""
	if e != nil {
		errstr = e.Error()
	} else {
		path, e = exec.LookPath("ssh")
		if e != nil {
			errstr = "no ssh client found in $PATH: " + e.Error()
		}
	}
	b, e := json.Marshal(map[string]string{"exe": exe, "path": path, "error": errstr})
	if e != nil || uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}

//export bc_ssh_none_auth
func bc_ssh_none_auth(id C.uint64_t, in *C.uint8_t, n C.uint64_t) C.int32_t {
	if !runtimeEngineContext() || n > 1024 || (n != 0 && in == nil) {
		return -1
	}
	c := connLookup(uint64(id))
	if c == nil {
		return -1
	}
	name := string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if name == "" {
		u, e := user.Current()
		if e != nil {
			return -1
		}
		name = u.Username
	}
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	raw, ch, req, e := gossh.NewClientConn(c, "tailcat", &gossh.ClientConfig{User: name, HostKeyCallback: gossh.InsecureIgnoreHostKey()})
	if e != nil {
		return 0
	}
	_ = gossh.NewClient(raw, ch, req).Close()
	return 1
}
