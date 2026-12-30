// Generic unbuffered token rendezvous, using pinned Go runtime channels.
// No sockets, listener policy, authorization, or connection implementation.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"math"
	"sync"
)

type rendezvous struct {
	data   chan uint64
	closed chan struct{}
}

var rendezvousHandles = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*rendezvous
}{entries: make(map[uint64]*rendezvous)}

func rvLookup(id uint64) *rendezvous {
	rendezvousHandles.Lock()
	defer rendezvousHandles.Unlock()
	return rendezvousHandles.entries[id]
}
func rvNew() uint64 {
	rendezvousHandles.Lock()
	defer rendezvousHandles.Unlock()
	if rendezvousHandles.next == math.MaxUint64 {
		return 0
	}
	rendezvousHandles.next++
	id := rendezvousHandles.next
	rendezvousHandles.entries[id] = &rendezvous{make(chan uint64), make(chan struct{})}
	return id
}

// Atomically retire the handle and broadcast closure. Calls already holding
// a reference keep it alive until their select completes.
func rvClose(id uint64) int32 {
	rendezvousHandles.Lock()
	defer rendezvousHandles.Unlock()
	r := rendezvousHandles.entries[id]
	if r == nil {
		return -1
	}
	delete(rendezvousHandles.entries, id)
	close(r.closed)
	return 0
}
func rvSend(id, token uint64) int32 {
	if token == 0 || token > math.MaxInt64 {
		return -4
	}
	r := rvLookup(id)
	if r == nil {
		return -1
	}
	select {
	case r.data <- token:
		return 0
	case <-r.closed:
		return -1
	}
}
func rvCtxError(err error) int64 {
	switch err {
	case context.Canceled:
		return -2
	case context.DeadlineExceeded:
		return -3
	default:
		return -4
	}
}
func rvRecv(id uint64, ctx context.Context) int64 {
	if e := ctx.Err(); e != nil {
		return rvCtxError(e)
	}
	r := rvLookup(id)
	if r == nil {
		return -1
	}
	select {
	case v := <-r.data:
		return int64(v)
	case <-r.closed:
		return -1
	case <-ctx.Done():
		return rvCtxError(ctx.Err())
	}
}

//export bc_rendezvous_new
func bc_rendezvous_new() C.uint64_t { return C.uint64_t(rvNew()) }

//export bc_rendezvous_close
func bc_rendezvous_close(id C.uint64_t) C.int32_t { return C.int32_t(rvClose(uint64(id))) }

//export bc_rendezvous_send
func bc_rendezvous_send(id, token C.uint64_t) C.int32_t {
	return C.int32_t(rvSend(uint64(id), uint64(token)))
}

//export bc_rendezvous_recv
func bc_rendezvous_recv(id, ctxID C.uint64_t) C.int64_t {
	ctx, ok := ioContext(uint64(ctxID))
	if !ok {
		return -4
	}
	return C.int64_t(rvRecv(uint64(id), ctx))
}
