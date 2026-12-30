// SPDX-License-Identifier: BSD-3-Clause
// Generic process pipe adapter restricted to the explicitly isolated synthetic commands.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"unsafe"
)

type procPipe struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
}

var procPipes = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*procPipe
}{entries: map[uint64]*procPipe{}}

func procLookup(id uint64) *procPipe {
	procPipes.Lock()
	defer procPipes.Unlock()
	return procPipes.entries[id]
}
func allowedFixtureArgv(a []string) bool {
	if releaseRuntimeEnabled() {
		return runtimeArgvSafe(a)
	}
	return len(a) == 1 && (a[0] == "/bin/cat" || a[0] == "/usr/bin/cat" || a[0] == "cat") || len(a) == 3 && (a[0] == "/bin/sh" || a[0] == "/usr/bin/sh" || a[0] == "sh") && a[1] == "-c" && (a[2] == "read line; echo got $line" || a[2] == `cat; echo "peer=$TAILCAT_PEER_KEY"` || a[2] == `cat; echo "cmd=$SSH_ORIGINAL_COMMAND"` || a[2] == "printf 'fixture exit\\n'; exit 37")
}

//export bc_proc_pipe_start
func bc_proc_pipe_start(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 16384 || out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	var q struct{ Argv, Env []string }
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil || !allowedFixtureArgv(q.Argv) {
		return -1
	}
	for _, v := range q.Env {
		if !(strings.HasPrefix(v, "TAILCAT_REMOTE_ADDR=") || strings.HasPrefix(v, "TAILCAT_LOCAL_ADDR=") || strings.HasPrefix(v, "TAILCAT_PEER_KEY=")) {
			return -1
		}
	}
	cmd := exec.Command(q.Argv[0], q.Argv[1:]...)
	cmd.Env = append(os.Environ(), q.Env...)
	cmd.Stderr = os.Stderr
	r := map[string]any{}
	var h uint64
	stdin, e := cmd.StdinPipe()
	if e == nil {
		var stdout io.ReadCloser
		stdout, e = cmd.StdoutPipe()
		if e == nil {
			e = cmd.Start()
			if e == nil {
				procPipes.Lock()
				procPipes.next++
				h = procPipes.next
				procPipes.entries[h] = &procPipe{cmd, stdin, stdout}
				procPipes.Unlock()
			} else {
				stdout.Close()
			}
		}
		if e != nil {
			stdin.Close()
		}
	}
	if e != nil {
		r["error"] = e.Error()
	}
	r["handle"] = h
	b, _ := json.Marshal(r)
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}

//export bc_proc_pipe_read
func bc_proc_pipe_read(h C.uint64_t, out *C.uint8_t, n C.uint64_t, status *C.int32_t) C.int64_t {
	p := procLookup(uint64(h))
	if p == nil || out == nil || n == 0 || n > 65536 || status == nil {
		return -1
	}
	x, e := p.stdout.Read(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(n)))
	*status = 0
	if e == io.EOF {
		*status = 1
	} else if e != nil {
		*status = 4
	}
	return C.int64_t(x)
}

//export bc_proc_pipe_write
func bc_proc_pipe_write(h C.uint64_t, in *C.uint8_t, n C.uint64_t) C.int64_t {
	p := procLookup(uint64(h))
	if p == nil || in == nil || n > 65536 {
		return -1
	}
	x, e := p.stdin.Write(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if e != nil {
		return -1
	}
	return C.int64_t(x)
}

//export bc_proc_pipe_stdin_close
func bc_proc_pipe_stdin_close(h C.uint64_t) C.int32_t {
	p := procLookup(uint64(h))
	if p == nil {
		return -1
	}
	if p.stdin.Close() != nil {
		return -2
	}
	return 0
}

//export bc_proc_pipe_wait
func bc_proc_pipe_wait(h C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	p := procLookup(uint64(h))
	if p == nil || out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	msg := ""
	if e := p.cmd.Wait(); e != nil {
		msg = fmt.Sprintf("%v exited: %v", p.cmd.Path, e)
	}
	if uint64(len(msg)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(msg)), msg)
	return C.int64_t(len(msg))
}

//export bc_proc_pipe_close
func bc_proc_pipe_close(h C.uint64_t) C.int32_t {
	procPipes.Lock()
	p := procPipes.entries[uint64(h)]
	delete(procPipes.entries, uint64(h))
	procPipes.Unlock()
	if p == nil {
		return -1
	}
	p.stdin.Close()
	p.stdout.Close()
	if p.cmd.ProcessState == nil {
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
	}
	return 0
}

//export bc_proc_pipe_validate
func bc_proc_pipe_validate(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 16384 || out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	var argv []string
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &argv) != nil || len(argv) == 0 {
		return -1
	}
	msg := ""
	if !allowedFixtureArgv(argv) {
		msg = "isolated fixture command required"
	} else {
		path, e := exec.LookPath(argv[0])
		if e != nil {
			msg = e.Error()
		} else {
			resolved := append([]string{path}, argv[1:]...)
			if !allowedFixtureArgv(resolved) {
				return -1
			}
			r, _ := json.Marshal(resolved)
			copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(r)), r)
			return C.int64_t(len(r))
		}
	}
	b, _ := json.Marshal(map[string]string{"error": msg})
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}

//export bc_proc_pipe_count
func bc_proc_pipe_count() C.uint64_t {
	procPipes.Lock()
	defer procPipes.Unlock()
	return C.uint64_t(procPipes.next)
}
