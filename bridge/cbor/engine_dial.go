// Generic guarded netstack dialing and connection handle registration.
// No external destination or normal-network dial from this fixture.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"math"
	"net"
	"net/netip"
	"time"
	"unsafe"
)

func registerConn(c net.Conn) uint64 {
	connHandles.Lock()
	defer connHandles.Unlock()
	if connHandles.next >= math.MaxInt64 {
		return 0
	}
	connHandles.next++
	connHandles.entries[connHandles.next] = c
	return connHandles.next
}

//export bc_engine_dial_tcp
func bc_engine_dial_tcp(h C.uint64_t, addr *C.uint8_t, n C.uint64_t, port C.uint16_t) C.uint64_t {
	if !runtimeEngineContext() || addr == nil || n == 0 || n > 128 || port == 0 {
		return 0
	}
	ip, e := netip.ParseAddr(string(unsafe.Slice((*byte)(unsafe.Pointer(addr)), int(n))))
	if e != nil || !netip.MustParsePrefix("fd7a:115c:a1e0::/48").Contains(ip) {
		return 0
	}
	systemHandles.Lock()
	s := systemHandles.entries[uint64(h)]
	if s == nil || s.engineProgress != 5 || !s.transportSet || s.peerCallbacks == nil {
		systemHandles.Unlock()
		return 0
	}
	ns := s.netstack
	cb := s.peerCallbacks
	systemHandles.Unlock()
	// Dial only the authenticated snapshot's actual peer, not arbitrary exit destinations.
	peer, ok := cb.ForIP(ip)
	if !ok || peer.IsSelf {
		return 0
	}
	if _, ok := cb.Config(peer.Node.Key()); !ok {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, e := ns.DialContextTCP(ctx, netip.AddrPortFrom(ip, uint16(port)))
	if e != nil {
		return 0
	}
	id := registerConn(c)
	if id == 0 {
		c.Close()
	}
	return C.uint64_t(id)
}

//export bc_engine_dial_udp
func bc_engine_dial_udp(h C.uint64_t, addr *C.uint8_t, n C.uint64_t, port C.uint16_t) C.uint64_t {
	if !runtimeEngineContext() || addr == nil || n == 0 || n > 128 || port == 0 {
		return 0
	}
	ip, e := netip.ParseAddr(string(unsafe.Slice((*byte)(unsafe.Pointer(addr)), int(n))))
	if e != nil || !netip.MustParsePrefix("fd7a:115c:a1e0::/48").Contains(ip) {
		return 0
	}
	systemHandles.Lock()
	s := systemHandles.entries[uint64(h)]
	if s == nil || s.engineProgress != 5 || !s.transportSet || s.peerCallbacks == nil || s.networkMap == nil || s.networkMap.SelfNode.Addresses().Len() != 1 {
		systemHandles.Unlock()
		return 0
	}
	ns := s.netstack
	cb := s.peerCallbacks
	own := s.networkMap.SelfNode.Addresses().At(0).Addr()
	systemHandles.Unlock()
	peer, ok := cb.ForIP(ip)
	if !ok || peer.IsSelf {
		return 0
	}
	if _, ok := cb.Config(peer.Node.Key()); !ok {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, e := ns.DialContextUDPWithBind(ctx, own, netip.AddrPortFrom(ip, uint16(port)))
	if e != nil {
		return 0
	}
	id := registerConn(c)
	if id == 0 {
		c.Close()
	}
	return C.uint64_t(id)
}
