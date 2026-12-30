// Pinned discovery codec and authenticated encryption. This function only
// constructs a packet; it neither opens sockets nor sends it.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"go4.org/mem"
	"net/netip"
	"tailscale.com/disco"
	"tailscale.com/types/key"
	"unsafe"
)

//export bc_disco_call_me_maybe
func bc_disco_call_me_maybe(priv *C.uint8_t, privLen C.uint64_t, peer *C.uint8_t, peerLen C.uint64_t, input *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if priv == nil || privLen != 32 || peer == nil || peerLen != 32 || input == nil || n > 16384 || out == nil || cap > 65536 {
		return -1
	}
	k := key.DiscoPrivateFromRaw32(mem.B(unsafe.Slice((*byte)(unsafe.Pointer(priv)), 32)))
	p := key.DiscoPublicFromRaw32(mem.B(unsafe.Slice((*byte)(unsafe.Pointer(peer)), 32)))
	if k.IsZero() || p.IsZero() {
		return -2
	}
	var texts []string
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(input)), int(n)), &texts) != nil || len(texts) == 0 || len(texts) > 64 {
		return -2
	}
	eps := make([]netip.AddrPort, 0, len(texts))
	for _, text := range texts {
		a, e := netip.ParseAddrPort(text)
		if e != nil {
			return -2
		}
		eps = append(eps, a)
	}
	payload := (&disco.CallMeMaybe{MyNumber: eps}).AppendMarshal(nil)
	pkt := append([]byte(disco.Magic), k.Public().AppendTo(nil)...)
	pkt = append(pkt, k.Shared(p).Seal(payload)...)
	if uint64(len(pkt)) > uint64(cap) {
		return -3
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(pkt)), pkt)
	return C.int64_t(len(pkt))
}
