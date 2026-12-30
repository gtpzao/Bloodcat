// Context-bound generic dial to an authenticated, configured peer within the
// existing isolated test namespace. No arbitrary destination or host network.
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

//export bc_engine_dial_context
func bc_engine_dial_context(h, ctxID C.uint64_t, udp C.int32_t, addr *C.uint8_t, n C.uint64_t, port C.uint16_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	var id uint64
	var message string
	writeResult := func() C.int64_t {
		raw, e := json.Marshal(map[string]any{"handle": id, "error": message})
		if e != nil || uint64(len(raw)) > uint64(cap) {
			if id != 0 {
				connHandles.Lock()
				c := connHandles.entries[id]
				delete(connHandles.entries, id)
				connHandles.Unlock()
				if c != nil {
					c.Close()
				}
			}
			return -1
		}
		copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
		return C.int64_t(len(raw))
	}
	if !runtimeEngineContext() {
		message = "isolated engine required"
		return writeResult()
	}
	if addr == nil || n == 0 || n > 128 || port == 0 || udp < 0 || udp > 1 {
		message = "invalid destination"
		return writeResult()
	}
	ctx, ok := ioContext(uint64(ctxID))
	if !ok {
		message = "invalid context handle"
		return writeResult()
	}
	ip, e := netip.ParseAddr(string(unsafe.Slice((*byte)(unsafe.Pointer(addr)), int(n))))
	if e != nil || !netip.MustParsePrefix("fd7a:115c:a1e0::/48").Contains(ip) {
		message = "isolated peer address required"
		return writeResult()
	}
	systemHandles.Lock()
	s := systemHandles.entries[uint64(h)]
	if s == nil || s.engineProgress != 5 || !s.transportSet || s.peerCallbacks == nil || s.networkMap == nil || s.networkMap.SelfNode.Addresses().Len() != 1 {
		systemHandles.Unlock()
		message = "use of closed network connection"
		return writeResult()
	}
	ns := s.netstack
	cb := s.peerCallbacks
	own := s.networkMap.SelfNode.Addresses().At(0).Addr()
	systemHandles.Unlock()
	peer, ok := cb.ForIP(ip)
	if !ok || peer.IsSelf {
		message = "unknown peer"
		return writeResult()
	}
	if _, ok = cb.Config(peer.Node.Key()); !ok {
		message = "unknown peer configuration"
		return writeResult()
	}
	dst := netip.AddrPortFrom(ip, uint16(port))
	var c net.Conn
	if udp == 0 {
		c, e = ns.DialContextTCP(ctx, dst)
	} else {
		c, e = ns.DialContextUDPWithBind(ctx, own, dst)
	}
	if e != nil {
		message = e.Error()
		return writeResult()
	}
	id = registerConn(c)
	if id == 0 {
		c.Close()
		message = "connection allocation failed"
	}
	return writeResult()
}
