// SPDX-License-Identifier: BSD-3-Clause
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"
)

var errSSHPTYUnavailable = errors.New("PTY unavailable")

type sshPTYConfig struct {
	Dir                     string
	Shell, Inherit, Fixture bool
	Argv, Env               []string
	Session                 uint64
	Width, Height           int
	Modes                   map[string]uint32
}
type sshPTYProcess interface {
	io.ReadWriteCloser
	Resize(w, h, x, y int) error
	Wait() int
}

var sshPTYs = struct {
	sync.Mutex
	next  uint64
	items map[uint64]sshPTYProcess
}{items: map[uint64]sshPTYProcess{}}

func sshProcessExitCode(e error) int {
	if e == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(e, &ee) {
		return ee.ExitCode()
	}
	return 1
}
func getSSHPTY(id uint64) sshPTYProcess {
	sshPTYs.Lock()
	defer sshPTYs.Unlock()
	return sshPTYs.items[id]
}

//export bc_ssh_pty_info
func bc_ssh_pty_info(id C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	s := getSSHSession(uint64(id))
	if s == nil || out == nil || cap < 512 || cap > 65536 || !s.ptyOK {
		return -1
	}
	b, e := json.Marshal(map[string]any{"Term": s.pty.Term, "Width": s.pty.Window.Width, "Height": s.pty.Window.Height, "Modes": s.pty.Modes})
	if e != nil || uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}

//export bc_ssh_pty_start
func bc_ssh_pty_start(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 65536 || out == nil || cap < 512 || cap > 8192 {
		return -1
	}
	var q sshPTYConfig
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -1
	}
	q.Fixture = false
	s := getSSHSession(q.Session)
	if s == nil || !s.ptyOK {
		return -1
	}
	s.session.DisablePTYEmulation()
	reply := map[string]any{"handle": uint64(0), "error": "", "unavailable": false}
	p, e := startPlatformSSHPTY(q)
	if e != nil {
		reply["error"] = e.Error()
		reply["unavailable"] = errors.Is(e, errSSHPTYUnavailable)
	} else {
		sshPTYs.Lock()
		sshPTYs.next++
		id := sshPTYs.next
		sshPTYs.items[id] = p
		sshPTYs.Unlock()
		reply["handle"] = id
	}
	b, _ := json.Marshal(reply)
	if uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}

//export bc_ssh_pty_read
func bc_ssh_pty_read(id C.uint64_t, out *C.uint8_t, n C.uint64_t, status *C.int32_t) C.int64_t {
	p := getSSHPTY(uint64(id))
	if p == nil || out == nil || n == 0 || n > 65536 || status == nil {
		return -1
	}
	count, e := p.Read(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(n)))
	*status = connStatus(e)
	return C.int64_t(count)
}

//export bc_ssh_pty_write
func bc_ssh_pty_write(id C.uint64_t, in *C.uint8_t, n C.uint64_t) C.int64_t {
	p := getSSHPTY(uint64(id))
	if p == nil || in == nil || n > 65536 {
		return -1
	}
	count, e := p.Write(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if e != nil {
		return -1
	}
	return C.int64_t(count)
}

//export bc_ssh_pty_wait
func bc_ssh_pty_wait(id C.uint64_t) C.int32_t {
	p := getSSHPTY(uint64(id))
	if p == nil {
		return 1
	}
	return C.int32_t(p.Wait())
}

//export bc_ssh_pty_close
func bc_ssh_pty_close(id C.uint64_t) C.int32_t {
	sshPTYs.Lock()
	p := sshPTYs.items[uint64(id)]
	delete(sshPTYs.items, uint64(id))
	sshPTYs.Unlock()
	if p == nil {
		return -1
	}
	_ = p.Close()
	return 0
}

//export bc_ssh_pty_resize
func bc_ssh_pty_resize(id C.uint64_t, w, h, x, y C.int32_t) C.int32_t {
	p := getSSHPTY(uint64(id))
	if p == nil {
		return -1
	}
	if p.Resize(int(w), int(h), int(x), int(y)) != nil {
		return -1
	}
	return 0
}

//export bc_ssh_pty_window_next
func bc_ssh_pty_window_next(id C.uint64_t, out *C.uint8_t, cap C.uint64_t, ms C.int32_t) C.int64_t {
	s := getSSHSession(uint64(id))
	if s == nil || !s.ptyOK || out == nil || cap < 512 || cap > 65536 || ms < 1 || ms > 500 {
		return -1
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case w, ok := <-s.win:
		if !ok {
			return -1
		}
		b, _ := json.Marshal(map[string]int{"Width": w.Width, "Height": w.Height, "X": w.WidthPixels, "Y": w.HeightPixels})
		if uint64(len(b)) > uint64(cap) {
			return -2
		}
		copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
		return C.int64_t(len(b))
	case <-timer.C:
		return 0
	case <-s.done:
		return -1
	case <-s.server.ctx.Done():
		return -1
	}
}

//export bc_ssh_pty_fixture_start
func bc_ssh_pty_fixture_start() C.uint64_t {
	if os.Getenv("BLOODCAT_TEST_PTY") != "1" {
		return 0
	}
	var args []string
	if runtime.GOOS == "windows" {
		root := os.Getenv("SystemRoot")
		if root == "" {
			return 0
		}
		args = []string{filepath.Join(root, "System32", "cmd.exe"), "/d", "/s", "/c", "echo BloodcatPTYFixture & exit /b 37"}
	} else {
		if !isolatedEngineContext() {
			return 0
		}
		args = []string{"/bin/sh", "-c", "printf 'BloodcatPTYFixture\\n'; exit 37"}
	}
	p, e := startPlatformSSHPTY(sshPTYConfig{Argv: args, Width: 80, Height: 24, Inherit: true, Fixture: true})
	if e != nil {
		return 0
	}
	sshPTYs.Lock()
	sshPTYs.next++
	id := sshPTYs.next
	sshPTYs.items[id] = p
	sshPTYs.Unlock()
	return C.uint64_t(id)
}
