// SPDX-License-Identifier: BSD-3-Clause
// Generic pinned netstack endpoint introspection and wait adapter.
// Existing isolated engine handles only; no socket creation.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"errors"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"math"
	"reflect"
	"sync"
	"tailscale.com/wgengine/netstack"
	"time"
	"unsafe"
)

func drainEngineStack(id uint64) *stack.Stack {
	if !runtimeEngineContext() {
		return nil
	}
	systemHandles.Lock()
	s := systemHandles.entries[id]
	if s == nil || s.netstack == nil || s.closed != 0 || s.engineProgress != 5 {
		systemHandles.Unlock()
		return nil
	}
	ns := s.netstack
	systemHandles.Unlock()
	return drainStackOf(ns)
}
func drainStackOf(ns *netstack.Impl) *stack.Stack {
	v := reflect.ValueOf(ns).Elem().FieldByName("ipstack")
	if !v.IsValid() || !v.CanAddr() {
		return nil
	}
	s, _ := reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem().Interface().(*stack.Stack)
	return s
}

var epSnapshots = struct {
	sync.Mutex
	next    uint64
	entries map[uint64][]stack.TransportEndpoint
}{entries: map[uint64][]stack.TransportEndpoint{}}

func getEPSnapshot(id uint64) ([]stack.TransportEndpoint, bool) {
	epSnapshots.Lock()
	defer epSnapshots.Unlock()
	e, ok := epSnapshots.entries[id]
	return e, ok
}

//export bc_engine_ep_snapshot
func bc_engine_ep_snapshot(h C.uint64_t) C.uint64_t {
	s := drainEngineStack(uint64(h))
	if s == nil {
		return 0
	}
	eps := s.RegisteredEndpoints()
	epSnapshots.Lock()
	defer epSnapshots.Unlock()
	if epSnapshots.next >= math.MaxInt64 {
		return 0
	}
	epSnapshots.next++
	id := epSnapshots.next
	epSnapshots.entries[id] = eps
	return C.uint64_t(id)
}

//export bc_engine_ep_count
func bc_engine_ep_count(id C.uint64_t) C.int64_t {
	eps, ok := getEPSnapshot(uint64(id))
	if !ok {
		return -1
	}
	return C.int64_t(len(eps))
}
func contextWaitStatus(err error) C.int32_t {
	if err == nil {
		return 0
	}
	if errors.Is(err, context.Canceled) {
		return 1
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return 2
	}
	return -1
}

//export bc_engine_ep_wait
func bc_engine_ep_wait(id, index, ctxID C.uint64_t) C.int32_t {
	eps, ok := getEPSnapshot(uint64(id))
	ctx, cok := ioContext(uint64(ctxID))
	if !ok || !cok || uint64(index) >= uint64(len(eps)) {
		return -1
	}
	ep := eps[uint64(index)]
	done := make(chan struct{})
	go func() { ep.Wait(); close(done) }()
	select {
	case <-done:
		return 0
	case <-ctx.Done():
		return contextWaitStatus(ctx.Err())
	}
}

//export bc_engine_ep_close
func bc_engine_ep_close(id C.uint64_t) C.int32_t {
	epSnapshots.Lock()
	defer epSnapshots.Unlock()
	if _, ok := epSnapshots.entries[uint64(id)]; !ok {
		return -1
	}
	delete(epSnapshots.entries, uint64(id))
	return 0
}

//export bc_engine_ep_states
func bc_engine_ep_states(h C.uint64_t) C.int64_t {
	s := drainEngineStack(uint64(h))
	if s == nil {
		return -1
	}
	var mask uint64
	for _, ep := range s.RegisteredEndpoints() {
		if se, ok := ep.(interface{ State() uint32 }); ok {
			v := se.State()
			if v < 63 {
				mask |= 1 << v
			}
		}
	}
	return C.int64_t(mask)
}

//export bc_context_delay
func bc_context_delay(ctxID C.uint64_t, ms C.uint32_t) C.int32_t {
	ctx, ok := ioContext(uint64(ctxID))
	if !ok || ms > 10000 {
		return -1
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return contextWaitStatus(ctx.Err())
	case <-timer.C:
		return 0
	}
}
