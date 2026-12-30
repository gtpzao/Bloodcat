//go:build windows

// SPDX-License-Identifier: BSD-3-Clause
package main

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// A companion can be enabled only by a build that pins the audited local-profile binary.
var bloodDeskSHA256 string

type yoloVisual struct {
	Port uint16 `json:"port"`
	PIN  string `json:"pin"`
}

func validVisual(v *yoloVisual) bool {
	if v == nil {
		return true
	}
	if v.Port < 1024 || len(v.PIN) != 6 {
		return false
	}
	for _, c := range v.PIN {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func verifyVisualFile(path, expected string) error {
	if len(expected) != 64 {
		return errors.New("Componente visual não habilitado nesta compilação")
	}
	f, e := os.Open(path)
	if e != nil {
		return errors.New("Componente visual não encontrado")
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 64*1024*1024 {
		return errors.New("Componente visual inválido")
	}
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return errors.New("Não foi possível verificar o componente visual")
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), expected) {
		return errors.New("Hash do componente visual não confere")
	}
	return nil
}

func visualCompanion() (string, error) {
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	path := filepath.Join(filepath.Dir(exe), "blooddesk-yolo.exe")
	if e = verifyVisualFile(path, bloodDeskSHA256); e != nil {
		return "", e
	}
	return path, nil
}

func ephemeralLoopbackPort() (uint16, error) {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return 0, e
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	if port < 1024 || port > 65535 {
		return 0, errors.New("Porta local inválida")
	}
	return uint16(port), nil
}

func newVisualGrant() (*yoloVisual, error) {
	p, e := ephemeralLoopbackPort()
	if e != nil {
		return nil, e
	}
	n, e := rand.Int(rand.Reader, big.NewInt(900000))
	if e != nil {
		return nil, e
	}
	return &yoloVisual{Port: p, PIN: fmt.Sprintf("%06d", n.Int64()+100000)}, nil
}

// All visual children share the existing kill-on-close YOLO job. No service or persistent startup is created.
func (r *runner) attachVisualChild(cmd *exec.Cmd) (<-chan error, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done || r.job == 0 {
		return nil, errors.New("Sessão YOLO In encerrada")
	}
	if e := cmd.Start(); e != nil {
		return nil, errors.New("Não foi possível iniciar o componente visual")
	}
	p, e := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if e == nil {
		e = windows.AssignProcessToJobObject(r.job, p)
		_ = windows.CloseHandle(p)
	}
	if e != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, errors.New("Não foi possível vincular a sessão visual ao encerramento YOLO In")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); close(done) }()
	return done, nil
}

func visualEnv(pin string) []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, x := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(x), "BDK_PIN=") {
			env = append(env, x)
		}
	}
	return append(env, "BDK_PIN="+pin)
}

func startVisualHost(r *runner, program string, v *yoloVisual) error {
	if !validVisual(v) || v == nil {
		return errors.New("Convite visual inválido")
	}
	cmd := exec.Command(program, "host", "--yolo-local", "--port", strconv.Itoa(int(v.Port)), "--gui-ipc", "--no-takeover")
	cmd.Dir = filepath.Dir(program)
	cmd.Env = visualEnv(v.PIN)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	// The upstream ready line contains secrets. Consume it privately rather than logging it.
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	cmd.Stderr = io.Discard
	done, e := r.attachVisualChild(cmd)
	if e != nil {
		return e
	}
	ready := make(chan bool, 1)
	go func() {
		defer close(ready)
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 4096), 65536)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "BDK_GUI|") {
				select {
				case ready <- true:
				default:
				}
			}
		}
	}()
	select {
	case v := <-ready:
		if v {
			return nil
		}
	case <-done:
	case <-time.After(15 * time.Second):
	}
	_ = cmd.Process.Kill()
	return errors.New("Componente visual não ficou pronto em loopback")
}

func visualForwardSpec(local, remote uint16) string { return fmt.Sprintf("%d:%d", local, remote) }

func startVisualViewer(r *runner, program string, local uint16, v *yoloVisual) {
	// Viewer is requested explicitly by joining an invitation that advertises visual access.
	// Wait for the authenticated SSH local forwarding listener, not a public network endpoint.
	target := fmt.Sprintf("127.0.0.1:%d", local)
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		done := r.done
		r.mu.Unlock()
		if done {
			return
		}
		c, e := net.DialTimeout("tcp4", target, 200*time.Millisecond)
		if e == nil {
			_ = c.Close()
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !time.Now().Before(deadline) {
		_, _ = r.Write([]byte("\nYOLO In: túnel visual não ficou pronto.\n"))
		return
	}
	cmd := exec.Command(program, "view", target)
	cmd.Dir = filepath.Dir(program)
	cmd.Env = visualEnv(v.PIN)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if _, e := r.attachVisualChild(cmd); e != nil {
		_, _ = r.Write([]byte("\nYOLO In: não foi possível abrir o visualizador.\n"))
		return
	}
	_, _ = r.Write([]byte("\nYOLO In: visualizador aberto pela conexão autorizada.\n"))
}
