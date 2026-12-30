// SPDX-License-Identifier: BSD-3-Clause
// Scoped dependency adapter for generic dial and local forwarding proof.
// Only the authentic configured peer or literal documentation fixture loopback
// destinations inside the guarded isolated engine are accepted.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"net"
	"net/netip"
	"unsafe"
)

//export bc_engine_local_dial
func bc_engine_local_dial(h, ctxID C.uint64_t, mode C.int32_t, network *C.uint8_t, nn C.uint64_t, address *C.uint8_t, an C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	var id uint64
	var message string
	write := func() C.int64_t {
		data, e := json.Marshal(map[string]any{"handle": id, "error": message})
		if e != nil || uint64(len(data)) > uint64(cap) {
			if id != 0 {
				_ = bc_conn_close(C.uint64_t(id))
			}
			return -1
		}
		copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(data)), data)
		return C.int64_t(len(data))
	}
	if !runtimeEngineContext() {
		message = "isolated engine required"
		return write()
	}
	if network == nil || nn == 0 || nn > 16 || address == nil || an == 0 || an > 256 || mode < 0 || mode > 2 {
		message = "invalid destination"
		return write()
	}
	nt := string(unsafe.Slice((*byte)(unsafe.Pointer(network)), int(nn)))
	addr := string(unsafe.Slice((*byte)(unsafe.Pointer(address)), int(an)))
	ctx, ok := ioContext(uint64(ctxID))
	if !ok {
		message = "invalid context handle"
		return write()
	}
	dst, e := netip.ParseAddrPort(addr)
	if e != nil {
		message = e.Error()
		return write()
	}
	if dst.Port() == 0 || dst.Addr().Zone() != "" {
		message = "invalid destination"
		return write()
	}
	systemHandles.Lock()
	s := systemHandles.entries[uint64(h)]
	if s == nil || s.engineProgress != 5 || !s.transportSet || s.peerCallbacks == nil || s.networkMap == nil || s.networkMap.SelfNode.Addresses().Len() != 1 || len(s.networkMap.Peers) != 1 {
		systemHandles.Unlock()
		message = "use of closed network connection"
		return write()
	}
	ns := s.netstack
	cb := s.peerCallbacks
	own := s.networkMap.SelfNode.Addresses().At(0).Addr()
	dialer := s.sys.Dialer.Get()
	systemHandles.Unlock()
	ip := dst.Addr()
	peer, ok := cb.ByIP(ip)
	if !ok || peer.IsZero() {
		message = "unknown peer"
		return write()
	}
	if _, ok = cb.Config(peer); !ok {
		message = "unknown peer configuration"
		return write()
	}
	actual, known := cb.ForIP(ip)
	localFixture := ip == netip.MustParseAddr("64:ff9b::7f00:1") || ip == netip.MustParseAddr("2001:db8::1")
	if mode == 0 {
		// Generic UserDial tests exercise only the configured peer; no DNS.
		if !known || actual.IsSelf || actual.Node.Key() != peer {
			message = "isolated peer address required"
			return write()
		}
	} else if !releaseRuntimeEnabled() && !localFixture && (!known || actual.IsSelf || actual.Node.Key() != peer) {
		message = "isolated local fixture required"
		return write()
	}
	var c net.Conn
	switch mode {
	case 0:
		c, e = dialer.UserDial(ctx, nt, addr)
	case 1:
		c, e = ns.DialContextTCP(ctx, dst)
	case 2:
		c, e = ns.DialContextUDPWithBind(ctx, own, dst)
	}
	if e != nil {
		message = e.Error()
		return write()
	}
	id = registerConn(c)
	if id == 0 {
		c.Close()
		message = "connection allocation failed"
	}
	return write()
}
