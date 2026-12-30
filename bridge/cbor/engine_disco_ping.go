// Pinned engine direct-path probes, guarded to the isolated configured peer.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"unsafe"
)

func engineKnownPeer(h uint64) (*subsystemHandle, tailcfg.NodeView, bool) {
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[h]
	if s == nil || s.engineProgress != 5 || !s.transportSet || s.networkMap == nil || len(s.networkMap.Peers) == 0 || s.peerCallbacks == nil {
		return nil, tailcfg.NodeView{}, false
	}
	p := s.networkMap.Peers[0]
	if _, ok := s.peerCallbacks.Config(p.Key()); !ok {
		return nil, tailcfg.NodeView{}, false
	}
	return s, p, true
}

//export bc_engine_tsmp_probe
func bc_engine_tsmp_probe(h C.uint64_t) C.int32_t {
	if !runtimeEngineContext() {
		return -5
	}
	s, p, ok := engineKnownPeer(uint64(h))
	if !ok {
		return -1
	}
	if p.Addresses().Len() > 0 {
		s.sys.Engine.Get().Ping(p.Addresses().At(0).Addr(), tailcfg.PingTSMP, 0, func(*ipnstate.PingResult) {})
	}
	return 0
}

//export bc_engine_disco_probe
func bc_engine_disco_probe(h, ctxID C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || out == nil || cap < 512 || cap > 65536 {
		return -1
	}
	s, p, ok := engineKnownPeer(uint64(h))
	if !ok {
		return -1
	}
	ctx, ok := ioContext(uint64(ctxID))
	if !ok {
		return -1
	}
	ch := make(chan *ipnstate.PingResult, 1)
	res := new(ipnstate.PingResult)
	s.sys.MagicSock.Get().Ping(p, res, 0, func(r *ipnstate.PingResult) {
		select {
		case ch <- r:
		default:
		}
	})
	var result *ipnstate.PingResult
	var message string
	select {
	case result = <-ch:
		if result != nil {
			message = result.Err
		}
	case <-ctx.Done():
		message = ctx.Err().Error()
	}
	raw, e := json.Marshal(map[string]any{"error": message, "result": result})
	if e != nil || uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}
