// SPDX-License-Identifier: BSD-3-Clause
// Precise pinned DERP send outcome; send exactly once. Guard unchanged.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"go4.org/mem"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"unsafe"
)

//export bc_engine_derp_send_detail
func bc_engine_derp_send_detail(h C.uint64_t, region C.int64_t, src *C.uint8_t, klen C.uint64_t, pkt *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	sent := false
	message := ""
	write := func() C.int64_t {
		raw, e := json.Marshal(map[string]any{"sent": sent, "error": message})
		if e != nil || uint64(len(raw)) > uint64(cap) {
			return -1
		}
		copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
		return C.int64_t(len(raw))
	}
	if !runtimeEngineContext() {
		message = "isolated engine required"
		return write()
	}
	if src == nil || klen != 32 || pkt == nil || n > 65536 {
		message = "invalid DERP send request"
		return write()
	}
	k := key.NodePublicFromRaw32(mem.B(unsafe.Slice((*byte)(unsafe.Pointer(src)), 32)))
	systemHandles.Lock()
	s := systemHandles.entries[uint64(h)]
	if s == nil || s.engineProgress != 5 || !s.transportSet {
		systemHandles.Unlock()
		message = "use of closed network connection"
		return write()
	}
	mc := s.sys.MagicSock.Get()
	systemHandles.Unlock()
	var e error
	sent, e = mc.SendDERPPacketTo(k, tailcfg.DERPRegionID(region), unsafe.Slice((*byte)(unsafe.Pointer(pkt)), int(n)))
	if e != nil {
		message = e.Error()
	}
	return write()
}
