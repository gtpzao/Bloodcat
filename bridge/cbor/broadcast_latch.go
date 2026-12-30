// Generic broadcast latch like a channel closed once; no network or protocol.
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

type latchEntry struct {
	mu           sync.Mutex
	signal, done chan struct{}
	set, closed  bool
}

var latchEntries = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*latchEntry
}{entries: map[uint64]*latchEntry{}}

func latchLookup(h uint64) *latchEntry {
	latchEntries.Lock()
	defer latchEntries.Unlock()
	return latchEntries.entries[h]
}

//export bc_latch_new
func bc_latch_new() C.uint64_t {
	latchEntries.Lock()
	defer latchEntries.Unlock()
	if latchEntries.next >= math.MaxInt64 {
		return 0
	}
	latchEntries.next++
	h := latchEntries.next
	latchEntries.entries[h] = &latchEntry{signal: make(chan struct{}), done: make(chan struct{})}
	return C.uint64_t(h)
}

//export bc_latch_signal
func bc_latch_signal(h C.uint64_t) C.int32_t {
	v := latchLookup(uint64(h))
	if v == nil {
		return -1
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return -1
	}
	if v.set {
		return 0
	}
	v.set = true
	close(v.signal)
	return 1
}

//export bc_latch_wait
func bc_latch_wait(h, ctxID C.uint64_t, ms C.uint32_t) C.int32_t {
	v := latchLookup(uint64(h))
	ctx, ok := ioContext(uint64(ctxID))
	if v == nil || !ok || ms > 10000 {
		return -2
	}
	v.mu.Lock()
	set, closed := v.set, v.closed
	v.mu.Unlock()
	if closed {
		return -2
	}
	if set {
		return 1
	}
	t := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer t.Stop()
	select {
	case <-v.signal:
		return 1
	case <-v.done:
		return -2
	case <-ctx.Done():
		return -1
	case <-t.C:
		return 0
	}
}

//export bc_latch_close
func bc_latch_close(h C.uint64_t) C.int32_t {
	latchEntries.Lock()
	v := latchEntries.entries[uint64(h)]
	delete(latchEntries.entries, uint64(h))
	latchEntries.Unlock()
	if v == nil {
		return -1
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.closed {
		v.closed = true
		close(v.done)
	}
	return 0
}
