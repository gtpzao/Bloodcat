// Generic one-shot timer dependency. No transport or timeout policy.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"math"
	"sync"
	"time"
)

type timerHandle struct {
	timer *time.Timer
	event chan struct{}
	done  chan struct{}
}

var timerHandles = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*timerHandle
}{entries: map[uint64]*timerHandle{}}

//export bc_timer_new
func bc_timer_new(ns C.int64_t) C.uint64_t {
	timerHandles.Lock()
	defer timerHandles.Unlock()
	if timerHandles.next == math.MaxUint64 {
		return 0
	}
	timerHandles.next++
	h := &timerHandle{event: make(chan struct{}, 1), done: make(chan struct{})}
	h.timer = time.AfterFunc(time.Duration(ns), func() {
		select {
		case <-h.done:
			return
		default:
		}
		select {
		case h.event <- struct{}{}:
		default:
		}
	})
	timerHandles.entries[timerHandles.next] = h
	return C.uint64_t(timerHandles.next)
}

//export bc_timer_reset
func bc_timer_reset(id C.uint64_t, ns C.int64_t) C.int32_t {
	timerHandles.Lock()
	defer timerHandles.Unlock()
	h := timerHandles.entries[uint64(id)]
	if h == nil {
		return -1
	}
	h.timer.Reset(time.Duration(ns))
	return 0
}

//export bc_timer_wait
func bc_timer_wait(id C.uint64_t) C.int32_t {
	timerHandles.Lock()
	h := timerHandles.entries[uint64(id)]
	timerHandles.Unlock()
	if h == nil {
		return -1
	}
	select {
	case <-h.done:
		return -1
	default:
	}
	select {
	case <-h.done:
		return -1
	case <-h.event:
		select {
		case <-h.done:
			return -1
		default:
			return 0
		}
	}
}

//export bc_timer_stop
func bc_timer_stop(id C.uint64_t) C.int32_t {
	timerHandles.Lock()
	defer timerHandles.Unlock()
	h := timerHandles.entries[uint64(id)]
	if h == nil {
		return -1
	}
	delete(timerHandles.entries, uint64(id))
	h.timer.Stop()
	close(h.done)
	return 0
}
