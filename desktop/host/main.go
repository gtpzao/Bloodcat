//go:build windows

// SPDX-License-Identifier: BSD-3-Clause
// Generic Windows process/pipe substrate for the native Blood UI.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type request struct {
	Op                          string
	Args                        []string
	InputFile, OutputFile, Text string
	sshAuthUntil                int64
}
type runner struct {
	mu                sync.Mutex
	cmd               *exec.Cmd
	job               windows.Handle
	stdin             io.WriteCloser
	send              chan string
	closedInput, done bool
	code              int
	log               []byte
	temp, addr        string
	out               io.Closer
	in                io.Closer
	yolo              *yoloState
}

var control = struct {
	sync.Mutex
	r *runner
}{}

func (r *runner) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.log = append(r.log, p...)
	if len(r.log) > 262144 {
		r.log = append([]byte(nil), r.log[len(r.log)-262144:]...)
	}
	return len(p), nil
}
func (r *runner) finishInput() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closedInput {
		return
	}
	r.closedInput = true
	if r.send != nil {
		close(r.send)
	}
}
func (r *runner) cleanup() {
	r.finishInput()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stdin != nil {
		_ = r.stdin.Close()
	}
	if r.job != 0 {
		_ = windows.CloseHandle(r.job)
		r.job = 0
	}
	if r.in != nil {
		_ = r.in.Close()
	}
	if r.out != nil {
		_ = r.out.Close()
	}
	if r.yolo != nil && r.yolo.timer != nil {
		r.yolo.timer.Stop()
	}
	r.addr = ""
	removeYoloFiles(r.temp)
	if r.temp != "" {
		_ = os.Remove(filepath.Join(r.temp, "address.txt"))
		_ = os.Remove(r.temp)
	}
}
func (r *runner) poll() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	expired := r.yolo != nil && r.yolo.mode == "host" && !r.yolo.deadline.After(time.Now())
	if expired {
		r.addr = ""
		r.yolo.invitation = nil
	}
	if !expired && r.addr == "" && !r.done && (r.yolo == nil || r.yolo.mode == "host") {
		if b, e := os.ReadFile(filepath.Join(r.temp, "address.txt")); e == nil && len(b) < 65536 {
			raw := strings.TrimSpace(string(b))
			if r.yolo != nil && r.yolo.mode == "host" {
				if r.yolo.invitation != nil {
					r.yolo.invitation.Address = raw
					r.yolo.rawAddress = raw
					if code, err := encodeYolo(r.yolo.invitation); err == nil {
						r.addr = code
						r.yolo.invitation = nil
					}
				}
			} else {
				r.addr = raw
			}
		}
	}
	output := string(r.log)
	mode := ""
	if r.yolo != nil {
		mode = r.yolo.mode
		if r.yolo.rawAddress != "" {
			output = strings.ReplaceAll(output, r.yolo.rawAddress, "[endereço privado YOLO In]")
		}
	}
	m := map[string]any{"running": !r.done, "exit_code": r.code, "output": output, "address": r.addr, "yolo_mode": mode, "invite_expired": expired}
	r.log = nil
	return m
}
func openJob(cmd *exec.Cmd) (windows.Handle, error) {
	job, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return 0, e
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); e != nil {
		windows.CloseHandle(job)
		return 0, e
	}
	p, e := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if e != nil {
		windows.CloseHandle(job)
		return 0, e
	}
	defer windows.CloseHandle(p)
	if e = windows.AssignProcessToJobObject(job, p); e != nil {
		windows.CloseHandle(job)
		return 0, e
	}
	return job, nil
}
func start(q request) (*runner, error) { return startAt(q, "") }
func startAt(q request, root string) (*runner, error) {
	if len(q.Args) < 1 || len(q.Args) > 128 {
		return nil, fmt.Errorf("invalid command")
	}
	for _, a := range q.Args {
		if strings.ContainsRune(a, 0) || len(a) > 65536 {
			return nil, fmt.Errorf("invalid argument")
		}
	}
	exe, e := os.Executable()
	if e != nil {
		return nil, e
	}
	program := filepath.Join(filepath.Dir(exe), "bloodcat.exe")
	if _, e = os.Stat(program); e != nil {
		return nil, fmt.Errorf("bloodcat.exe not found beside GUI")
	}
	if root == "" {
		root, e = os.MkdirTemp("", "bloodcat-gui-")
	}
	if e != nil {
		return nil, e
	}
	r := &runner{temp: root, code: -1}
	ok := false
	defer func() {
		if !ok {
			r.cleanup()
		}
	}()
	cmd := exec.Command(program, q.Args...)
	r.cmd = cmd
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), "TAILCAT_ADDR_FILE="+filepath.Join(root, "address.txt"))
	if q.sshAuthUntil > 0 {
		cmd.Env = append(cmd.Env, "BLOODCAT_YOLO_SSH_AUTH_UNTIL="+strconv.FormatInt(q.sshAuthUntil, 10))
	}
	cmd.Stderr = r
	cmd.Stdout = r
	if q.OutputFile != "" {
		f, e := os.OpenFile(q.OutputFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return nil, fmt.Errorf("output must be a new file: %w", e)
		}
		r.out = f
		cmd.Stdout = f
	}
	if q.InputFile != "" {
		f, e := os.Open(q.InputFile)
		if e != nil {
			return nil, e
		}
		r.in = f
		cmd.Stdin = f
	} else {
		pipe, e := cmd.StdinPipe()
		if e != nil {
			return nil, e
		}
		r.stdin = pipe
		r.send = make(chan string, 16)
	}
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	job, e := openJob(cmd)
	if e != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("could not manage process lifetime: %w", e)
	}
	r.job = job
	if r.send != nil {
		go func() {
			defer r.stdin.Close()
			for text := range r.send {
				if _, e := io.WriteString(r.stdin, text); e != nil {
					return
				}
			}
		}()
	}
	go func() {
		e := cmd.Wait()
		r.finishInput()
		r.mu.Lock()
		r.code = 0
		if e != nil {
			r.code = cmd.ProcessState.ExitCode()
			r.log = append(r.log, []byte("\n"+e.Error()+"\n")...)
		}
		r.done = true
		if r.yolo != nil {
			// An ended SSH session must also terminate any attached visual child.
			if r.job != 0 {
				_ = windows.TerminateJobObject(r.job, 0)
			}
			if r.yolo.timer != nil {
				r.yolo.timer.Stop()
			}
			r.addr = ""
			removeYoloFiles(r.temp)
		}
		if r.out != nil {
			_ = r.out.Close()
			r.out = nil
		}
		if r.in != nil {
			_ = r.in.Close()
			r.in = nil
		}
		r.mu.Unlock()
	}()
	ok = true
	return r, nil
}
func errResult(e error) map[string]any { return map[string]any{"error": e.Error()} }
func operate(q request) map[string]any {
	control.Lock()
	defer control.Unlock()
	r := control.r
	switch q.Op {
	case "yolo_generate", "yolo_generate_visual", "yolo_connect":
		if r != nil {
			r.mu.Lock()
			busy := !r.done
			r.mu.Unlock()
			if busy {
				return errResult(fmt.Errorf("Encerre a sessão atual antes de iniciar YOLO In"))
			}
			r.cleanup()
		}
		var next *runner
		var e error
		if q.Op == "yolo_generate" || q.Op == "yolo_generate_visual" {
			next, e = generateYolo(q.Op == "yolo_generate_visual")
		} else {
			next, e = connectYolo(q.Text)
		}
		if e != nil {
			control.r = nil
			return errResult(e)
		}
		control.r = next
		return next.poll()
	case "start":
		if r != nil {
			r.mu.Lock()
			busy := !r.done
			r.mu.Unlock()
			if busy {
				return errResult(fmt.Errorf("process already running"))
			}
			r.cleanup()
		}
		next, e := start(q)
		if e != nil {
			control.r = nil
			return errResult(e)
		}
		control.r = next
		return next.poll()
	case "poll":
		if r == nil {
			return map[string]any{"running": false, "exit_code": 0}
		}
		return r.poll()
	case "stop":
		if r != nil {
			r.mu.Lock()
			if r.job != 0 {
				_ = windows.TerminateJobObject(r.job, 1)
			}
			r.mu.Unlock()
			r.finishInput()
		}
		return map[string]any{"ok": true}
	case "send":
		if r == nil {
			return errResult(fmt.Errorf("no active process"))
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.closedInput || r.send == nil || r.done {
			return errResult(fmt.Errorf("input is closed"))
		}
		if len(q.Text) > 65536 {
			return errResult(fmt.Errorf("input too large"))
		}
		select {
		case r.send <- q.Text:
			return map[string]any{"ok": true}
		default:
			return errResult(fmt.Errorf("input queue busy"))
		}
	case "eof":
		if r != nil {
			r.finishInput()
		}
		return map[string]any{"ok": true}
	case "shutdown":
		if r != nil {
			r.mu.Lock()
			if r.job != 0 {
				_ = windows.TerminateJobObject(r.job, 1)
			}
			r.mu.Unlock()
			r.cleanup()
		}
		control.r = nil
		return map[string]any{"ok": true}
	}
	return errResult(fmt.Errorf("unknown command"))
}

//export bc_gui_process
func bc_gui_process(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || out == nil || n > 1<<20 || cap > 1<<20 {
		return -1
	}
	var q request
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -1
	}
	b, e := json.Marshal(operate(q))
	if e != nil || uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}
func main() {}
