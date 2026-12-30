//go:build windows

// SPDX-License-Identifier: BSD-3-Clause
// Generic Windows ConPTY OS adapter; policy and session orchestration in Blood.
package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"strings"
	"sync"
	"unsafe"
)

var platformKernel = windows.NewLazySystemDLL("kernel32.dll")
var platformCreatePseudoConsole = platformKernel.NewProc("CreatePseudoConsole")
var platformUpdateProcThreadAttribute = platformKernel.NewProc("UpdateProcThreadAttribute")
var platformSetConsoleCtrlHandler = platformKernel.NewProc("SetConsoleCtrlHandler")
var platformClearInheritedCtrlC = sync.OnceFunc(func() { platformSetConsoleCtrlHandler.Call(0, 0) })

func startPlatformSSHPTY(q sshPTYConfig) (sshPTYProcess, error) {
	if platformCreatePseudoConsole.Find() != nil {
		return nil, errSSHPTYUnavailable
	}
	platformClearInheritedCtrlC()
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
	return startPlatformConPTY(cmd, q.Width, q.Height)
}
func (c *platformConPTY) Read(b []byte) (int, error)  { return c.outRead.Read(b) }
func (c *platformConPTY) Write(b []byte) (int, error) { return c.inWrite.Write(b) }
func (c *platformConPTY) Wait() int {
	code, e := c.WaitExitCode()
	c.CloseConsole()
	if e != nil {
		return 1
	}
	return code
}

// conPTY is a Windows pseudoconsole with a single process attached to it.
type platformConPTY struct {
	inWrite *os.File // the attached process reads its input from here
	outRead *os.File // the attached process's output is read from here
	proc    windows.Handle

	mu     sync.Mutex // guards hpc and closed: Resize races CloseConsole
	hpc    windows.Handle
	closed bool
}

// startConPTY creates a pseudoconsole with the given dimensions and starts a
// process attached to it, taking the program arguments, environment, and
// working directory from cmd. The command is never started via the exec
// package: pseudoconsole attachment requires creating the process directly.
func startPlatformConPTY(cmd *exec.Cmd, width, height int) (*platformConPTY, error) {
	// CreatePseudoConsole rejects empty dimensions, which SSH clients
	// without a real terminal (ssh -tt from a pipe, say) can send.
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	inRead, inWrite, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outRead, outWrite, err := os.Pipe()
	if err != nil {
		inRead.Close()
		inWrite.Close()
		return nil, err
	}

	var hpc windows.Handle
	err = windows.CreatePseudoConsole(
		windows.Coord{X: int16(width), Y: int16(height)},
		windows.Handle(inRead.Fd()),
		windows.Handle(outWrite.Fd()),
		0, &hpc)
	// The pseudoconsole duplicates the handles it needs, so our copies
	// of its two pipe ends are closed here regardless of error.
	inRead.Close()
	outWrite.Close()
	if err != nil {
		inWrite.Close()
		outRead.Close()
		return nil, fmt.Errorf("CreatePseudoConsole: %w", err)
	}
	cleanup := func() {
		windows.ClosePseudoConsole(hpc)
		inWrite.Close()
		outRead.Close()
	}

	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		cleanup()
		return nil, err
	}
	defer attrs.Delete()
	if err := updatePlatformPseudoConsoleAttr(attrs.List(), hpc); err != nil {
		cleanup()
		return nil, err
	}

	cmdLine, err := windows.UTF16FromString(windows.ComposeCommandLine(cmd.Args))
	if err != nil {
		cleanup()
		return nil, err
	}
	var dir *uint16
	if cmd.Dir != "" {
		dir, err = windows.UTF16PtrFromString(cmd.Dir)
		if err != nil {
			cleanup()
			return nil, err
		}
	}
	env, err := platformEnvBlock(cmd.Env)
	if err != nil {
		cleanup()
		return nil, err
	}

	si := &windows.StartupInfoEx{
		// STARTF_USESTDHANDLES with the std handles left NULL keeps
		// the child from inheriting this process's console handles;
		// without it the child's output bypasses the pseudoconsole
		// and lands on the parent's console.
		StartupInfo: windows.StartupInfo{
			Cb:    uint32(unsafe.Sizeof(windows.StartupInfoEx{})),
			Flags: windows.STARTF_USESTDHANDLES,
		},
		ProcThreadAttributeList: attrs.List(),
	}
	var pi windows.ProcessInformation
	err = windows.CreateProcess(nil, &cmdLine[0], nil, nil, false,
		windows.CREATE_UNICODE_ENVIRONMENT|windows.EXTENDED_STARTUPINFO_PRESENT,
		env, dir, &si.StartupInfo, &pi)
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("CreateProcess: %w", err)
	}
	windows.CloseHandle(pi.Thread)

	return &platformConPTY{
		inWrite: inWrite,
		outRead: outRead,
		proc:    pi.Process,
		hpc:     hpc,
	}, nil
}

// updatePlatformPseudoConsoleAttr sets the pseudoconsole attribute on the list.
// It calls UpdateProcThreadAttribute directly rather than through the
// x/sys/windows wrapper: the attribute's value is the pseudoconsole handle
// itself rather than a pointer, and converting a handle to the wrapper's
// unsafe.Pointer argument trips go vet's unsafeptr check.
func updatePlatformPseudoConsoleAttr(list *windows.ProcThreadAttributeList, hpc windows.Handle) error {
	r1, _, e1 := platformUpdateProcThreadAttribute.Call(
		uintptr(unsafe.Pointer(list)),
		0,
		windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE,
		uintptr(hpc),
		unsafe.Sizeof(hpc),
		0, 0)
	if r1 == 0 {
		return e1
	}
	return nil
}

// Resize changes the pseudoconsole dimensions. It is a no-op after
// CloseConsole.
func (c *platformConPTY) Resize(width, height, x, y int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	return windows.ResizePseudoConsole(c.hpc, windows.Coord{X: int16(width), Y: int16(height)})
}

// WaitExitCode waits for the attached process to exit and returns its exit
// code.
func (c *platformConPTY) WaitExitCode() (int, error) {
	if _, err := windows.WaitForSingleObject(c.proc, windows.INFINITE); err != nil {
		return 0, err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(c.proc, &code); err != nil {
		return 0, err
	}
	return int(code), nil
}

// CloseConsole closes the pseudoconsole itself, without touching the pipes
// or the process handle.
func (c *platformConPTY) CloseConsole() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		windows.ClosePseudoConsole(c.hpc)
		c.closed = true
	}
}

// Close releases everything: the pseudoconsole if still open, both pipe
// ends, and the process handle.
func (c *platformConPTY) Close() error {
	c.CloseConsole()
	c.inWrite.Close()
	c.outRead.Close()
	windows.CloseHandle(c.proc)
	return nil
}

// envBlock converts a []string of key=value pairs to the UTF-16,
// NUL-separated, double-NUL-terminated block CreateProcess expects.
// Windows environment keys are case-insensitive and duplicates are not
// allowed in the block, so later entries (such as client-provided TERM or
// LANG values appended after os.Environ) replace earlier ones.
func platformEnvBlock(env []string) (*uint16, error) {
	seen := make(map[string]int) // uppercased key -> index in list
	var list []string
	for _, kv := range env {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		uk := strings.ToUpper(k)
		if i, dup := seen[uk]; dup {
			list[i] = kv
		} else {
			seen[uk] = len(list)
			list = append(list, kv)
		}
	}
	var block []uint16
	for _, kv := range list {
		u, err := windows.UTF16FromString(kv) // NUL-terminated
		if err != nil {
			return nil, err
		}
		block = append(block, u...)
	}
	block = append(block, 0)
	return &block[0], nil
}
