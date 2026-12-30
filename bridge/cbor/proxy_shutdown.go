// SPDX-License-Identifier: BSD-3-Clause
// Generic connection shutdown and pinned gVisor waiter adapter.
// No socket creation and no transport logic.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/waiter"
	"math"
	"reflect"
	"sync"
	"time"
	"unsafe"
)

type closeWriter interface{ CloseWrite() error }

//export bc_conn_shutdown_write
func bc_conn_shutdown_write(id C.uint64_t) C.int32_t {
	c := connLookup(uint64(id))
	if c == nil {
		return -1
	}
	w, ok := c.(closeWriter)
	if !ok {
		return 0
	}
	_ = w.CloseWrite()
	return 1
}

//export bc_conn_halfclose
func bc_conn_halfclose(id C.uint64_t) C.int32_t {
	c := connLookup(uint64(id))
	if c == nil {
		return 2
	}
	w, ok := c.(closeWriter)
	if !ok {
		return -2
	}
	return connStatus(w.CloseWrite())
}

//export bc_conn_readiness
func bc_conn_readiness(id C.uint64_t) C.int32_t {
	c := connLookup(uint64(id))
	if c == nil {
		return -1
	}
	tcpConn, ok := c.(*gonet.TCPConn)
	if !ok {
		return -2
	}
	ev := reflect.ValueOf(tcpConn).Elem().FieldByName("ep")
	if !ev.IsValid() || !ev.CanAddr() {
		return -2
	}
	type readableEndpoint interface {
		Readiness(waiter.EventMask) waiter.EventMask
	}
	ep, ok := reflect.NewAt(ev.Type(), unsafe.Pointer(ev.UnsafeAddr())).Elem().Interface().(readableEndpoint)
	if !ok {
		return -2
	}
	if ep.Readiness(waiter.EventIn|waiter.EventHUp|waiter.EventErr) != 0 {
		return 1
	}
	return 0
}

type stateEndpoint interface{ State() uint32 }
type drainSubscription struct {
	ep    stateEndpoint
	queue *waiter.Queue
	entry waiter.Entry
	event <-chan struct{}
}

var drainSubscriptions = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*drainSubscription
}{entries: map[uint64]*drainSubscription{}}

func drainLookup(id uint64) *drainSubscription {
	drainSubscriptions.Lock()
	defer drainSubscriptions.Unlock()
	return drainSubscriptions.entries[id]
}

//export bc_conn_drain_subscribe
func bc_conn_drain_subscribe(id C.uint64_t) C.uint64_t {
	c, ok := connLookup(uint64(id)).(*gonet.TCPConn)
	if !ok {
		return 0
	}
	// The pinned gVisor version exposes neither endpoint nor its waiter.
	// This is the original dependency adapter, guarded against layout drift.
	v := reflect.ValueOf(c).Elem()
	ev, qv := v.FieldByName("ep"), v.FieldByName("wq")
	if !ev.IsValid() || !qv.IsValid() || !ev.CanAddr() || !qv.CanAddr() {
		return 0
	}
	ep, ok := reflect.NewAt(ev.Type(), unsafe.Pointer(ev.UnsafeAddr())).Elem().Interface().(stateEndpoint)
	if !ok {
		return 0
	}
	q, ok := reflect.NewAt(qv.Type(), unsafe.Pointer(qv.UnsafeAddr())).Elem().Interface().(*waiter.Queue)
	if !ok || q == nil {
		return 0
	}
	s := &drainSubscription{ep: ep, queue: q}
	s.entry, s.event = waiter.NewChannelEntry(waiter.EventHUp)
	drainSubscriptions.Lock()
	defer drainSubscriptions.Unlock()
	if drainSubscriptions.next >= math.MaxInt64 {
		return 0
	}
	drainSubscriptions.next++
	id2 := drainSubscriptions.next
	q.EventRegister(&s.entry)
	drainSubscriptions.entries[id2] = s
	return C.uint64_t(id2)
}

//export bc_conn_drain_pending
func bc_conn_drain_pending(id C.uint64_t) C.int32_t {
	s := drainLookup(uint64(id))
	if s == nil {
		return -1
	}
	switch tcp.EndpointState(s.ep.State()) {
	case tcp.StateClosing, tcp.StateLastAck:
		return 1
	default:
		return 0
	}
}

//export bc_conn_drain_wait
func bc_conn_drain_wait(id C.uint64_t, ns C.int64_t) C.int32_t {
	s := drainLookup(uint64(id))
	if s == nil || ns < 0 || int64(ns) > int64(10*time.Second) {
		return -1
	}
	timer := time.NewTimer(time.Duration(ns))
	defer timer.Stop()
	select {
	case <-s.event:
		return 1
	case <-timer.C:
		return 0
	}
}

//export bc_conn_drain_unsubscribe
func bc_conn_drain_unsubscribe(id C.uint64_t) C.int32_t {
	drainSubscriptions.Lock()
	s := drainSubscriptions.entries[uint64(id)]
	delete(drainSubscriptions.entries, uint64(id))
	drainSubscriptions.Unlock()
	if s == nil {
		return -1
	}
	s.queue.EventUnregister(&s.entry)
	return 0
}
