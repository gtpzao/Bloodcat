// Pinned engine status/endpoint snapshot dependency, isolated engine only.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"sync"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/wgengine"
	"time"
	"unsafe"
)

type endpointSlot struct {
	mu        sync.Mutex
	version   uint64
	valid     bool
	endpoints []string
	notify    chan struct{}
	done      chan struct{}
	closed    bool
}

var endpointSlots = struct {
	sync.Mutex
	entries map[uint64]*endpointSlot
}{entries: map[uint64]*endpointSlot{}}

func endpointSlotFor(h uint64) *endpointSlot {
	endpointSlots.Lock()
	defer endpointSlots.Unlock()
	return endpointSlots.entries[h]
}
func (s *endpointSlot) publish(st *wgengine.Status, e error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.version++
	s.valid = e == nil && st != nil
	s.endpoints = nil
	if s.valid {
		for _, ep := range st.LocalAddrs {
			s.endpoints = append(s.endpoints, ep.Addr.String())
		}
	}
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

//export bc_engine_endpoint_bind
func bc_engine_endpoint_bind(h C.uint64_t) C.int32_t {
	if !runtimeEngineContext() {
		return -5
	}
	systemHandles.Lock()
	s := systemHandles.entries[uint64(h)]
	if s == nil || s.engineProgress != 5 {
		systemHandles.Unlock()
		return -1
	}
	eng := s.sys.Engine.Get()
	systemHandles.Unlock()
	endpointSlots.Lock()
	if endpointSlots.entries[uint64(h)] != nil {
		endpointSlots.Unlock()
		return -1
	}
	slot := &endpointSlot{notify: make(chan struct{}, 1), done: make(chan struct{})}
	endpointSlots.entries[uint64(h)] = slot
	endpointSlots.Unlock()
	eng.SetStatusCallback(slot.publish)
	eng.RequestStatus()
	return 0
}

//export bc_engine_endpoint_next
func bc_engine_endpoint_next(h, after C.uint64_t, out *C.uint8_t, cap C.uint64_t, timeoutMS C.uint32_t) C.int64_t {
	if out == nil || cap > 65536 || timeoutMS > 10000 {
		return -1
	}
	slot := endpointSlotFor(uint64(h))
	if slot == nil {
		return -1
	}
	timer := time.NewTimer(time.Duration(timeoutMS) * time.Millisecond)
	defer timer.Stop()
	for {
		slot.mu.Lock()
		if slot.closed {
			slot.mu.Unlock()
			return 0
		}
		if slot.version > uint64(after) {
			raw, e := json.Marshal(map[string]any{"version": slot.version, "valid": slot.valid, "endpoints": slot.endpoints})
			slot.mu.Unlock()
			if e != nil || uint64(len(raw)) > uint64(cap) {
				return -2
			}
			copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
			return C.int64_t(len(raw))
		}
		slot.mu.Unlock()
		select {
		case <-slot.done:
			return 0
		case <-timer.C:
			return 0
		case <-slot.notify:
		}
	}
}

//export bc_engine_endpoint_close
func bc_engine_endpoint_close(h C.uint64_t) C.int32_t { return closeEndpointSlot(uint64(h)) }
func closeEndpointSlot(h uint64) C.int32_t {
	endpointSlots.Lock()
	slot := endpointSlots.entries[uint64(h)]
	delete(endpointSlots.entries, uint64(h))
	endpointSlots.Unlock()
	if slot == nil {
		return -1
	}
	slot.mu.Lock()
	defer slot.mu.Unlock()
	if !slot.closed {
		slot.closed = true
		close(slot.done)
	}
	return 0
}

//export bc_engine_status_json
func bc_engine_status_json(h C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || out == nil || cap > 1<<20 {
		return -1
	}
	systemHandles.Lock()
	s := systemHandles.entries[uint64(h)]
	if s == nil || s.engineProgress != 5 || !s.transportSet {
		systemHandles.Unlock()
		return -1
	}
	eng := s.sys.Engine.Get()
	mc := s.sys.MagicSock.Get()
	systemHandles.Unlock()
	sb := ipnstate.StatusBuilder{WantPeers: true}
	mc.UpdateStatus(&sb)
	eng.UpdateStatus(&sb)
	raw, e := json.Marshal(sb.Status())
	if e != nil || uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}
