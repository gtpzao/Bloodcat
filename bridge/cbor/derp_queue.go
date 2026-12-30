// Generic DERP callback queue ABI. Packet filtering by caller-specified prefix;
// all actual authorization and protocol parsing remain in Blood.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"bloodcat.local/cborbridge/enginecore"
	"encoding/json"
	"go4.org/mem"
	"math"
	"sync"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"time"
	"unsafe"
)

var derpQueues = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*enginecore.DERPQueue
}{entries: map[uint64]*enginecore.DERPQueue{}}

func derpQueue(id uint64) *enginecore.DERPQueue {
	derpQueues.Lock()
	defer derpQueues.Unlock()
	return derpQueues.entries[id]
}

//export bc_derp_queue_new
func bc_derp_queue_new(prefix *C.uint8_t, n C.uint64_t) C.uint64_t {
	if prefix == nil || n > 16 {
		return 0
	}
	derpQueues.Lock()
	defer derpQueues.Unlock()
	if derpQueues.next == math.MaxUint64 {
		return 0
	}
	derpQueues.next++
	derpQueues.entries[derpQueues.next] = enginecore.NewDERPQueue(unsafe.Slice((*byte)(unsafe.Pointer(prefix)), int(n)))
	return C.uint64_t(derpQueues.next)
}

//export bc_derp_queue_close
func bc_derp_queue_close(id C.uint64_t) C.int32_t {
	derpQueues.Lock()
	q := derpQueues.entries[uint64(id)]
	delete(derpQueues.entries, uint64(id))
	derpQueues.Unlock()
	if q == nil {
		return -1
	}
	q.Close()
	return 0
}

//export bc_derp_queue_next
func bc_derp_queue_next(id C.uint64_t, out *C.uint8_t, cap C.uint64_t, timeoutMS C.uint32_t) C.int64_t {
	q := derpQueue(uint64(id))
	if q == nil || out == nil || cap > 1<<20 || timeoutMS > 10000 {
		return -1
	}
	ev, ok := q.Next(time.Duration(timeoutMS) * time.Millisecond)
	if !ok {
		return 0
	}
	packet := make([]int, len(ev.Packet))
	for i, b := range ev.Packet {
		packet[i] = int(b)
	}
	raw, e := json.Marshal(map[string]any{"id": ev.ID, "region": ev.Region, "src": ev.Source.String(), "packet": packet})
	if e != nil || uint64(len(raw)) > uint64(cap) {
		q.Respond(ev.ID, false)
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}

//export bc_derp_queue_respond
func bc_derp_queue_respond(id, ev C.uint64_t, handled C.int32_t) C.int32_t {
	q := derpQueue(uint64(id))
	if q == nil || !q.Respond(uint64(ev), handled != 0) {
		return -1
	}
	return 0
}

//export bc_derp_queue_fixture
func bc_derp_queue_fixture(id C.uint64_t, region C.int64_t, src *C.uint8_t, klen C.uint64_t, pkt *C.uint8_t, n C.uint64_t) C.int32_t {
	q := derpQueue(uint64(id))
	if q == nil || src == nil || klen != 32 || pkt == nil || n > 65536 {
		return -1
	}
	k := key.NodePublicFromRaw32(mem.B(unsafe.Slice((*byte)(unsafe.Pointer(src)), 32)))
	if q.Dispatch(tailcfg.DERPRegionID(region), k, unsafe.Slice((*byte)(unsafe.Pointer(pkt)), int(n))) {
		return 1
	}
	return 0
}

//export bc_engine_derp_bind
func bc_engine_derp_bind(h, qid C.uint64_t) C.int32_t {
	q := derpQueue(uint64(qid))
	if q == nil {
		return -1
	}
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(h)]
	if s == nil || s.engineConfig == nil || s.engineProgress != 0 || s.closed != 0 {
		return -1
	}
	s.engineConfig.OnDERPRecv = q.Dispatch
	return 0
}

//export bc_engine_derp_send
func bc_engine_derp_send(h C.uint64_t, region C.int64_t, src *C.uint8_t, klen C.uint64_t, pkt *C.uint8_t, n C.uint64_t) C.int32_t {
	if !runtimeEngineContext() {
		return -5
	}
	if src == nil || klen != 32 || pkt == nil || n > 65536 {
		return -1
	}
	k := key.NodePublicFromRaw32(mem.B(unsafe.Slice((*byte)(unsafe.Pointer(src)), 32)))
	systemHandles.Lock()
	s := systemHandles.entries[uint64(h)]
	if s == nil || s.engineProgress != 5 || !s.transportSet {
		systemHandles.Unlock()
		return -1
	}
	mc := s.sys.MagicSock.Get()
	systemHandles.Unlock()
	sent, e := mc.SendDERPPacketTo(k, tailcfg.DERPRegionID(region), unsafe.Slice((*byte)(unsafe.Pointer(pkt)), int(n)))
	if e != nil {
		return -2
	}
	if !sent {
		return -3
	}
	return 0
}
