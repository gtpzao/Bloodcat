// SPDX-License-Identifier: BSD-3-Clause
// SSH session and subprocess I/O dependency adapter. Synthetic commands only.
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
	"strings"
	"sync"
	"unsafe"
)

type sshProcess struct {
	cmd            *exec.Cmd
	stdin          io.WriteCloser
	stdout, stderr io.ReadCloser
}

var sshProcesses = struct {
	sync.Mutex
	next  uint64
	items map[uint64]*sshProcess
}{items: map[uint64]*sshProcess{}}

func getSSHProcess(id uint64) *sshProcess {
	sshProcesses.Lock()
	defer sshProcesses.Unlock()
	return sshProcesses.items[id]
}
func allowedSSHFixtureArgv(a []string) bool {
	return allowedFixtureArgv(a) || len(a) == 3 && (a[0] == "/bin/sh" || a[0] == "/usr/bin/sh" || a[0] == "sh") && a[1] == "-c" && a[2] == "printf 'fixture stdout\\n'; printf 'fixture stderr\\n' >&2; exit 37"
}
func sshFixtureCommand(argv, env []string, dir string, shell, inherit bool) (*exec.Cmd, bool) {
	if releaseRuntimeEnabled() {
		if !runtimeArgvSafe(argv) || !runtimeEnvSafe(env) || strings.ContainsRune(dir, 0) {
			return nil, false
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = dir
		if inherit {
			cmd.Env = append(os.Environ(), env...)
		} else {
			cmd.Env = env
		}
		return cmd, true
	}
	if !shell {
		if !allowedSSHFixtureArgv(argv) || !validSSHFixtureEnv(env) {
			return nil, false
		}
	} else {
		if len(argv) < 2 || (argv[0] != "/bin/sh" && argv[0] != "/usr/bin/sh") {
			return nil, false
		}
		if argv[1] == "-l" && len(argv) == 2 {
			argv = []string{argv[0]}
		} else if len(argv) != 3 || argv[1] != "-c" || (argv[2] != "echo hi" && argv[2] != "echo authenticated" && argv[2] != "printf 'shell fixture\\n'" && argv[2] != "echo hello-from-ssh" && argv[2] != "exit 42" && argv[2] != "echo out-marker && echo err-marker >&2" && argv[2] != "echo LANG=$LANG LC_ALL=$LC_ALL" && argv[2] != "echo peer=$TAILCAT_PEER_KEY" && argv[2] != "tty" && argv[2] != "echo $TERM") {
			return nil, false
		}
		if _, e := rootedFixturePath(dir); e != nil {
			return nil, false
		}
		for _, v := range env {
			k, _, ok := strings.Cut(v, "=")
			if !ok {
				return nil, false
			}
			if k == "SHELL" || k == "USER" || k == "HOME" || k == "PATH" {
				continue
			}
			if !validSSHFixtureEnv([]string{v}) {
				return nil, false
			}
		}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	if inherit {
		cmd.Env = append(os.Environ(), env...)
	} else {
		cmd.Env = env
	}
	return cmd, true
}
func validSSHFixtureEnv(env []string) bool {
	for _, v := range env {
		k, _, ok := strings.Cut(v, "=")
		if !ok {
			return false
		}
		if k != "TERM" && k != "LANG" && !strings.HasPrefix(k, "LC_") && k != "TAILCAT_REMOTE_ADDR" && k != "TAILCAT_LOCAL_ADDR" && k != "TAILCAT_PEER_KEY" && k != "SSH_ORIGINAL_COMMAND" {
			return false
		}
	}
	return true
}

//export bc_ssh_proc_start
func bc_ssh_proc_start(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 65536 || out == nil || cap < 512 || cap > 8192 {
		return -1
	}
	var q struct {
		Argv, Env      []string
		Dir            string
		Shell, Inherit bool
	}
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -1
	}
	cmd, ok := sshFixtureCommand(q.Argv, q.Env, q.Dir, q.Shell, q.Inherit)
	if !ok {
		return -1
	}
	reply := map[string]any{"handle": uint64(0), "error": ""}
	var h uint64
	phase := "stdin pipe"
	stdin, e := cmd.StdinPipe()
	if e == nil {
		phase = "stdout pipe"
		var stdout io.ReadCloser
		stdout, e = cmd.StdoutPipe()
		if e == nil {
			phase = "stderr pipe"
			var stderr io.ReadCloser
			stderr, e = cmd.StderrPipe()
			if e == nil {
				phase = "start"
				e = cmd.Start()
				if e == nil {
					sshProcesses.Lock()
					sshProcesses.next++
					h = sshProcesses.next
					sshProcesses.items[h] = &sshProcess{cmd, stdin, stdout, stderr}
					sshProcesses.Unlock()
				} else {
					stderr.Close()
				}
			}
			if e != nil {
				stdout.Close()
			}
		}
		if e != nil {
			stdin.Close()
		}
	}
	if e != nil {
		reply["error"] = phase + ": " + e.Error()
	}
	reply["handle"] = h
	b, _ := json.Marshal(reply)
	if uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}

//export bc_ssh_proc_read
func bc_ssh_proc_read(id C.uint64_t, stream C.int32_t, out *C.uint8_t, n C.uint64_t, status *C.int32_t) C.int64_t {
	p := getSSHProcess(uint64(id))
	if p == nil || out == nil || n == 0 || n > 65536 || status == nil {
		return -1
	}
	var r io.Reader
	if stream == 0 {
		r = p.stdout
	} else if stream == 1 {
		r = p.stderr
	} else {
		return -1
	}
	count, e := r.Read(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(n)))
	*status = connStatus(e)
	return C.int64_t(count)
}

//export bc_ssh_proc_write
func bc_ssh_proc_write(id C.uint64_t, in *C.uint8_t, n C.uint64_t) C.int64_t {
	p := getSSHProcess(uint64(id))
	if p == nil || in == nil || n > 65536 {
		return -1
	}
	count, e := p.stdin.Write(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if e != nil {
		return -1
	}
	return C.int64_t(count)
}

//export bc_ssh_proc_stdin_close
func bc_ssh_proc_stdin_close(id C.uint64_t) C.int32_t {
	p := getSSHProcess(uint64(id))
	if p == nil {
		return -1
	}
	_ = p.stdin.Close()
	return 0
}

//export bc_ssh_proc_wait
func bc_ssh_proc_wait(id C.uint64_t) C.int32_t {
	p := getSSHProcess(uint64(id))
	if p == nil {
		return 1
	}
	e := p.cmd.Wait()
	if e == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(e, &ee) {
		return C.int32_t(ee.ExitCode())
	}
	return 1
}

//export bc_ssh_proc_close
func bc_ssh_proc_close(id C.uint64_t) C.int32_t {
	sshProcesses.Lock()
	p := sshProcesses.items[uint64(id)]
	delete(sshProcesses.items, uint64(id))
	sshProcesses.Unlock()
	if p == nil {
		return -1
	}
	_ = p.stdin.Close()
	_ = p.stdout.Close()
	_ = p.stderr.Close()
	if p.cmd.ProcessState == nil {
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
	}
	return 0
}

//export bc_ssh_session_read
func bc_ssh_session_read(id C.uint64_t, out *C.uint8_t, n C.uint64_t, status *C.int32_t) C.int64_t {
	s := getSSHSession(uint64(id))
	if s == nil || out == nil || n == 0 || n > 65536 || status == nil {
		return -1
	}
	count, e := s.session.Read(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(n)))
	*status = connStatus(e)
	return C.int64_t(count)
}

//export bc_ssh_session_write
func bc_ssh_session_write(id C.uint64_t, stream C.int32_t, in *C.uint8_t, n C.uint64_t) C.int64_t {
	s := getSSHSession(uint64(id))
	if s == nil || in == nil || n > 65536 {
		return -1
	}
	var w io.Writer
	if stream == 0 {
		w = s.session
	} else if stream == 1 {
		w = s.session.Stderr()
	} else {
		return -1
	}
	count, e := w.Write(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if e != nil {
		return -1
	}
	return C.int64_t(count)
}
