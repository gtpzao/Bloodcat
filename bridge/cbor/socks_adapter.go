// SPDX-License-Identifier: BSD-3-Clause
// Generic isolated SOCKS5 dependency adapter. All destination policy in Blood.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"tailscale.com/net/socks5"
	"tailscale.com/types/logger"
	"time"
	"unsafe"
)

type socksReq struct {
	ID               uint64
	Network, Address string
	reply            chan sockReply
}
type trackedSocksConn struct {
	net.Conn
	owner *socksOwner
	once  sync.Once
}

func (c *trackedSocksConn) Close() error {
	var e error
	c.once.Do(func() { e = c.Conn.Close(); c.owner.mu.Lock(); delete(c.owner.active, c); c.owner.mu.Unlock() })
	return e
}

type sockReply struct {
	conn net.Conn
	err  error
}
type socksOwner struct {
	mu      sync.Mutex
	next    uint64
	ctx     context.Context
	cancel  context.CancelFunc
	ln      net.Listener
	queue   chan *socksReq
	pending map[uint64]*socksReq
	active  map[net.Conn]bool
}

var socksRegistry = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*socksOwner
}{entries: map[uint64]*socksOwner{}}

func socksLookup(id uint64) *socksOwner {
	socksRegistry.Lock()
	defer socksRegistry.Unlock()
	return socksRegistry.entries[id]
}
func (s *socksOwner) dial(_ context.Context, network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	s.mu.Lock()
	s.next++
	q := &socksReq{ID: s.next, Network: network, Address: address, reply: make(chan sockReply, 1)}
	s.pending[q.ID] = q
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, q.ID)
		s.mu.Unlock()
		select {
		case r := <-q.reply:
			if r.conn != nil {
				_ = r.conn.Close()
			}
		default:
		}
	}()
	select {
	case s.queue <- q:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case reply := <-q.reply:
		return reply.conn, reply.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

//export bc_socks_open
func bc_socks_open(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 256 || out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	addr := string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	ap, e := netip.ParseAddrPort(addr)
	if !releaseRuntimeEnabled() && (e != nil || !ap.Addr().IsLoopback()) {
		return -1
	}
	ln, e := net.Listen("tcp", addr)
	if e != nil {
		return -1
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &socksOwner{ctx: ctx, cancel: cancel, ln: ln, queue: make(chan *socksReq, 128), pending: map[uint64]*socksReq{}, active: map[net.Conn]bool{}}
	socksRegistry.Lock()
	socksRegistry.next++
	id := socksRegistry.next
	socksRegistry.entries[id] = s
	socksRegistry.Unlock()
	server := &socks5.Server{Logf: logger.Discard, Dialer: s.dial}
	go func() { _ = server.Serve(ln) }()
	raw, _ := json.Marshal(map[string]any{"handle": id, "address": ln.Addr().String()})
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}

//export bc_socks_next
func bc_socks_next(id C.uint64_t, out *C.uint8_t, cap C.uint64_t, ms C.uint32_t) C.int64_t {
	s := socksLookup(uint64(id))
	if s == nil || out == nil || cap < 512 || cap > 4096 || ms > 1000 {
		return -1
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-s.ctx.Done():
		return -1
	case <-timer.C:
		return 0
	case q := <-s.queue:
		raw, _ := json.Marshal(map[string]any{"id": q.ID, "network": q.Network, "address": q.Address})
		if uint64(len(raw)) > uint64(cap) {
			return -2
		}
		copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
		return C.int64_t(len(raw))
	}
}

//export bc_socks_respond
func bc_socks_respond(id, req, conn C.uint64_t) C.int32_t {
	s := socksLookup(uint64(id))
	if s == nil {
		if conn != 0 {
			bc_conn_close(conn)
		}
		return -1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	q := s.pending[uint64(req)]
	if q == nil {
		if conn != 0 {
			bc_conn_close(conn)
		}
		return -1
	}
	delete(s.pending, uint64(req))
	r := sockReply{err: fmt.Errorf("dial refused")}
	if conn != 0 {
		connHandles.Lock()
		c := connHandles.entries[uint64(conn)]
		delete(connHandles.entries, uint64(conn))
		connHandles.Unlock()
		if c != nil {
			wrapped := &trackedSocksConn{Conn: c, owner: s}
			s.active[wrapped] = true
			r = sockReply{conn: wrapped}
		}
	}
	q.reply <- r
	return 0
}

//export bc_socks_close
func bc_socks_close(id C.uint64_t) C.int32_t {
	socksRegistry.Lock()
	s := socksRegistry.entries[uint64(id)]
	delete(socksRegistry.entries, uint64(id))
	socksRegistry.Unlock()
	if s == nil {
		return -1
	}
	s.cancel()
	_ = s.ln.Close()
	s.mu.Lock()
	active := make([]net.Conn, 0, len(s.active))
	for c := range s.active {
		active = append(active, c)
	}
	s.mu.Unlock()
	for _, c := range active {
		_ = c.Close()
	}
	return 0
}
