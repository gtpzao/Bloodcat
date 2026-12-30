// Generic callback/event ABI. Policy and accepted-connection ownership remain Blood-side.
// Binding is limited to the existing isolated test engine.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"bloodcat.local/cborbridge/enginecore"
	"encoding/json"
	"math"
	"sync"
	"time"
	"unsafe"
)

var flowQueues = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*enginecore.FlowQueue
}{entries: map[uint64]*enginecore.FlowQueue{}}

func flowQueue(id uint64) *enginecore.FlowQueue {
	flowQueues.Lock()
	defer flowQueues.Unlock()
	return flowQueues.entries[id]
}

//export bc_flow_queue_new
func bc_flow_queue_new() C.uint64_t {
	flowQueues.Lock()
	defer flowQueues.Unlock()
	if flowQueues.next == math.MaxInt64 {
		return 0
	}
	flowQueues.next++
	flowQueues.entries[flowQueues.next] = enginecore.NewFlowQueueWithTimeout(0)
	return C.uint64_t(flowQueues.next)
}

//export bc_flow_queue_bind
func bc_flow_queue_bind(h, id C.uint64_t) C.int32_t {
	if !runtimeEngineContext() {
		return -5
	}
	q := flowQueue(uint64(id))
	if q == nil {
		return -1
	}
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(h)]
	if s == nil || s.engineProgress != 3 || s.netstack == nil || s.netstack.GetTCPHandlerForFlow != nil || s.netstack.GetUDPHandlerForFlow != nil {
		return -1
	}
	q.Install(s.netstack)
	return 0
}

//export bc_flow_queue_close
func bc_flow_queue_close(id C.uint64_t) C.int32_t {
	flowQueues.Lock()
	q := flowQueues.entries[uint64(id)]
	delete(flowQueues.entries, uint64(id))
	flowQueues.Unlock()
	if q == nil {
		return -1
	}
	q.Close()
	return 0
}

//export bc_flow_queue_next
func bc_flow_queue_next(id C.uint64_t, out *C.uint8_t, cap C.uint64_t, timeoutMS C.uint32_t) C.int64_t {
	return flowQueueNext(id, out, cap, timeoutMS, 0)
}

//export bc_flow_queue_next_kind
func bc_flow_queue_next_kind(id C.uint64_t, out *C.uint8_t, cap C.uint64_t, timeoutMS C.uint32_t, kind C.int32_t) C.int64_t {
	if kind < 1 || kind > 2 {
		return -1
	}
	return flowQueueNext(id, out, cap, timeoutMS, int(kind))
}
func flowQueueNext(id C.uint64_t, out *C.uint8_t, cap C.uint64_t, timeoutMS C.uint32_t, kind int) C.int64_t {
	q := flowQueue(uint64(id))
	if q == nil || out == nil || cap > 1<<20 || timeoutMS > 10000 {
		return -1
	}
	r, d, ok := q.NextKind(kind, time.Duration(timeoutMS)*time.Millisecond)
	if !ok {
		return 0
	}
	var raw []byte
	var err error
	var connID uint64
	if r != nil {
		raw, err = json.Marshal(map[string]any{"kind": "route", "id": r.ID, "udp": r.UDP, "src": r.Src.String(), "dst": r.Dst.String()})
	} else {
		connID = registerConn(d.Conn)
		if connID != 0 && d.Release != nil {
			connHandles.Lock()
			connHandles.releases[connID] = d.Release
			connHandles.Unlock()
		}
		if connID == 0 {
			d.Conn.Close()
			if d.Release != nil {
				d.Release()
			}
			return -2
		}
		raw, err = json.Marshal(map[string]any{"kind": "delivery", "token": d.Token, "udp": d.UDP, "conn": connID})
	}
	if err != nil || uint64(len(raw)) > uint64(cap) {
		if r != nil {
			q.Respond(r.ID, 0)
		} else {
			_ = bc_conn_close(C.uint64_t(connID))
		}
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}

//export bc_flow_queue_respond
func bc_flow_queue_respond(id, event, token C.uint64_t) C.int32_t {
	q := flowQueue(uint64(id))
	if q == nil || !q.Respond(uint64(event), uint64(token)) {
		return -1
	}
	return 0
}
