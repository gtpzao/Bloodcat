// Generic net.Conn registry and explicitly in-memory test fixture.
// No dialing, listening, network access, or Tailcat behavior here.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"io"
	"math"
	"net"
	"sync"
	"time"
	"unsafe"
)

var connHandles = struct {
	sync.Mutex
	next     uint64
	entries  map[uint64]net.Conn
	releases map[uint64]func()
}{entries: make(map[uint64]net.Conn), releases: make(map[uint64]func())}

func connLookup(id uint64) net.Conn {
	connHandles.Lock()
	defer connHandles.Unlock()
	return connHandles.entries[id]
}

//export bc_conn_close
func bc_conn_close(id C.uint64_t) C.int32_t {
	connHandles.Lock()
	c := connHandles.entries[uint64(id)]
	release := connHandles.releases[uint64(id)]
	delete(connHandles.releases, uint64(id))
	delete(connHandles.entries, uint64(id))
	connHandles.Unlock()
	if release != nil {
		defer release()
	}
	if c == nil {
		return -1
	}
	if c.Close() != nil {
		return -2
	}
	return 0
}

//export bc_pipe_fixture
func bc_pipe_fixture(out *C.uint64_t, n C.uint64_t) C.int32_t {
	if out == nil || n != 2 {
		return -1
	}
	connHandles.Lock()
	defer connHandles.Unlock()
	if connHandles.next > math.MaxInt64-2 {
		return -1
	}
	a, b := net.Pipe()
	connHandles.next++
	x := connHandles.next
	connHandles.next++
	y := connHandles.next
	connHandles.entries[x] = a
	connHandles.entries[y] = b
	ids := unsafe.Slice(out, 2)
	ids[0] = C.uint64_t(x)
	ids[1] = C.uint64_t(y)
	return 0
}

//export bc_conn_read_fixture
func bc_conn_read_fixture(id C.uint64_t, out *C.uint8_t, n C.uint64_t) C.int64_t {
	c := connLookup(uint64(id))
	if c == nil || out == nil || n == 0 || n > 65536 {
		return -1
	}
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	got, err := c.Read(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(n)))
	if got > 0 {
		return C.int64_t(got)
	}
	if err == io.EOF {
		return 0
	}
	return -2
}

//export bc_conn_write_fixture
func bc_conn_write_fixture(id C.uint64_t, in *C.uint8_t, n C.uint64_t) C.int64_t {
	c := connLookup(uint64(id))
	if c == nil || in == nil || n == 0 || n > 65536 {
		return -1
	}
	c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	got, err := c.Write(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if err != nil {
		return -2
	}
	return C.int64_t(got)
}
