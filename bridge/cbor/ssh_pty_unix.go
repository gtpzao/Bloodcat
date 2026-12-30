//go:build linux || darwin

// SPDX-License-Identifier: BSD-3-Clause
package main

import (
	"fmt"
	"github.com/creack/pty"
	"github.com/u-root/u-root/pkg/termios"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

type unixSSHPTY struct {
	mu     sync.Mutex
	master *os.File
	cmd    *exec.Cmd
	closed bool
}

func startPlatformSSHPTY(q sshPTYConfig) (sshPTYProcess, error) {
	master, tty, e := pty.Open()
	if e != nil {
		return nil, fmt.Errorf("pty open: %w", e)
	}
	defer tty.Close()
	if rc, e := tty.SyscallConn(); e == nil {
		_ = rc.Control(func(fd uintptr) {
			tios, e := termios.GTTY(int(fd))
			if e != nil {
				return
			}
			tios.Row = q.Height
			tios.Col = q.Width
			for k, v := range q.Modes {
				if k == "tty_op_ispeed" {
					tios.Ispeed = int(v)
					continue
				}
				if k == "tty_op_ospeed" {
					tios.Ospeed = int(v)
					continue
				}
				if _, ok := tios.CC[k]; ok {
					tios.CC[k] = uint8(v)
					continue
				}
				if _, ok := tios.Opts[k]; ok {
					tios.Opts[k] = v > 0
				}
			}
			_, _ = tios.STTY(int(fd))
		})
	}
	var cmd *exec.Cmd
	if q.Fixture {
		cmd = exec.Command(q.Argv[0], q.Argv[1:]...)
		cmd.Env = append(os.Environ(), q.Env...)
	} else {
		var ok bool
		cmd, ok = sshFixtureCommand(q.Argv, q.Env, q.Dir, q.Shell, q.Inherit)
		if !ok {
			return nil, fmt.Errorf("isolated shell command required")
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setctty: true, Setsid: true}
	cmd.Stdin = tty
	cmd.Stdout = tty
	cmd.Stderr = tty
	if e = cmd.Start(); e != nil {
		master.Close()
		return nil, fmt.Errorf("start: %w", e)
	}
	return &unixSSHPTY{master: master, cmd: cmd}, nil
}
func (p *unixSSHPTY) Read(b []byte) (int, error)  { return p.master.Read(b) }
func (p *unixSSHPTY) Write(b []byte) (int, error) { return p.master.Write(b) }
func (p *unixSSHPTY) Resize(w, h, x, y int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return io.ErrClosedPipe
	}
	return pty.Setsize(p.master, &pty.Winsize{Rows: uint16(h), Cols: uint16(w), X: uint16(x), Y: uint16(y)})
}
func (p *unixSSHPTY) Wait() int { return sshProcessExitCode(p.cmd.Wait()) }
func (p *unixSSHPTY) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	return p.master.Close()
}
