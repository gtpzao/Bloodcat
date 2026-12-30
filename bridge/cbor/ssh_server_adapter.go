// SPDX-License-Identifier: BSD-3-Clause
// SSH protocol dependency adapter. Blood chooses capabilities and credentials.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	ssh "github.com/tailscale/gliderssh"
	gossh "golang.org/x/crypto/ssh"
	"net"
	"os"
	"strconv"
	"sync"
	"time"
	"unsafe"
)

type sshServerConfig struct {
	Conn               uint64
	PEM                string
	AllowNone          bool
	Keys               []string
	SFTP, AllowForward bool
}
type sshSessionEvent struct {
	ID        uint64
	Kind, Raw string
	Env       []string
	PTY       bool
}
type sshSessionExit struct {
	Code    int
	Message string
}
type sshSessionBridge struct {
	session ssh.Session
	server  *sshServerBridge
	finish  chan sshSessionExit
	done    chan struct{}
	pty     ssh.Pty
	win     <-chan ssh.Window
	ptyOK   bool
}
type sshServerBridge struct {
	conn   net.Conn
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	events chan sshSessionEvent
}

var sshServers = struct {
	sync.Mutex
	next  uint64
	items map[uint64]*sshServerBridge
}{items: map[uint64]*sshServerBridge{}}
var sshSessions = struct {
	sync.Mutex
	next  uint64
	items map[uint64]*sshSessionBridge
}{items: map[uint64]*sshSessionBridge{}}

func getSSHServer(id uint64) *sshServerBridge {
	sshServers.Lock()
	defer sshServers.Unlock()
	return sshServers.items[id]
}
func getSSHSession(id uint64) *sshSessionBridge {
	sshSessions.Lock()
	defer sshSessions.Unlock()
	return sshSessions.items[id]
}
func finishSSHSession(id uint64, code int, message string) bool {
	s := getSSHSession(id)
	if s == nil {
		return false
	}
	select {
	case s.finish <- sshSessionExit{code, message}:
	case <-s.done:
		return false
	case <-s.server.ctx.Done():
		return false
	}
	select {
	case <-s.done:
		return true
	case <-s.server.ctx.Done():
		return false
	}
}
func (h *sshServerBridge) session(sess ssh.Session, kind string) {
	ptyReq, winCh, isPTY := sess.Pty()
	s := &sshSessionBridge{session: sess, server: h, finish: make(chan sshSessionExit, 1), done: make(chan struct{}), pty: ptyReq, win: winCh, ptyOK: isPTY}
	sshSessions.Lock()
	sshSessions.next++
	id := sshSessions.next
	sshSessions.items[id] = s
	sshSessions.Unlock()
	defer func() { close(s.done); sshSessions.Lock(); delete(sshSessions.items, id); sshSessions.Unlock() }()
	pty := isPTY
	select {
	case h.events <- sshSessionEvent{ID: id, Kind: kind, Raw: sess.RawCommand(), Env: sess.Environ(), PTY: pty}:
	case <-h.ctx.Done():
		_ = sess.Exit(1)
		return
	}
	select {
	case exit := <-s.finish:
		if exit.Message != "" {
			_, _ = sess.Stderr().Write([]byte(exit.Message))
		}
		_ = sess.Exit(exit.Code)
	case <-h.ctx.Done():
		_ = sess.Exit(1)
	case <-sess.Context().Done():
	}
}

// A temporary pairing authorization limits new authentication, not an established SSH connection.
func sshInvitationOpen(raw string, now time.Time) bool {
	if raw == "" {
		return true
	}
	deadline, err := strconv.ParseInt(raw, 10, 64)
	return err == nil && deadline > now.Unix()
}

//export bc_ssh_server_start
func bc_ssh_server_start(in *C.uint8_t, n C.uint64_t) C.uint64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > maxInput {
		return 0
	}
	var q sshServerConfig
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return 0
	}
	c := connLookup(q.Conn)
	if c == nil {
		return 0
	}
	signer, e := gossh.ParsePrivateKey([]byte(q.PEM))
	if e != nil {
		return 0
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &sshServerBridge{conn: c, ctx: ctx, cancel: cancel, done: make(chan struct{}), events: make(chan sshSessionEvent, 64)}
	keys := map[string]bool{}
	for _, k := range q.Keys {
		keys[k] = true
	}
	subsystems := map[string]ssh.SubsystemHandler{}
	if q.SFTP {
		subsystems["sftp"] = func(s ssh.Session) { h.session(s, "sftp") }
	}
	srv := &ssh.Server{Handler: func(s ssh.Session) { h.session(s, "session") }, ChannelHandlers: map[string]ssh.ChannelHandler{"session": ssh.DefaultSessionHandler, "direct-tcpip": ssh.DirectTCPIPHandler}, RequestHandlers: map[string]ssh.RequestHandler{}, SubsystemHandlers: subsystems, LocalPortForwardingCallback: func(ctx ssh.Context, host string, port uint32) bool {
		return q.AllowForward && port > 0 && port <= 65535 && net.ParseIP(host).IsLoopback()
	}}
	if q.AllowNone {
		srv.NoClientAuthHandler = func(ssh.Context) error { return nil }
	} else {
		srv.PublicKeyHandler = func(_ ssh.Context, k ssh.PublicKey) error {
			if !sshInvitationOpen(os.Getenv("BLOODCAT_YOLO_SSH_AUTH_UNTIL"), time.Now()) {
				return errors.New("SSH pairing invitation expired")
			}
			if keys[hex.EncodeToString(k.Marshal())] {
				return nil
			}
			return errors.New("SSH public key is not authorized")
		}
	}
	srv.AddHostKey(signer)
	sshServers.Lock()
	sshServers.next++
	id := sshServers.next
	sshServers.items[id] = h
	sshServers.Unlock()
	go func() { defer close(h.done); defer cancel(); srv.HandleConn(c) }()
	return C.uint64_t(id)
}

//export bc_ssh_server_next
func bc_ssh_server_next(id C.uint64_t, out *C.uint8_t, cap C.uint64_t, ms C.int32_t) C.int64_t {
	h := getSSHServer(uint64(id))
	if h == nil || out == nil || cap < 512 || cap > maxInput || ms < 1 || ms > 500 {
		return -1
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case q := <-h.events:
		b, e := json.Marshal(q)
		if e != nil || uint64(len(b)) > uint64(cap) {
			return -2
		}
		copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
		return C.int64_t(len(b))
	case <-timer.C:
		return 0
	case <-h.ctx.Done():
		return -1
	}
}

//export bc_ssh_session_exit
func bc_ssh_session_exit(id C.uint64_t, code C.int32_t, in *C.uint8_t, n C.uint64_t) C.int32_t {
	if n > 65536 || (n > 0 && in == nil) {
		return -1
	}
	msg := string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if !finishSSHSession(uint64(id), int(code), msg) {
		return -1
	}
	return 0
}

//export bc_ssh_server_close
func bc_ssh_server_close(id C.uint64_t) C.int32_t {
	sshServers.Lock()
	h := sshServers.items[uint64(id)]
	delete(sshServers.items, uint64(id))
	sshServers.Unlock()
	if h == nil {
		return -1
	}
	h.cancel()
	_ = h.conn.Close()
	<-h.done
	return 0
}
