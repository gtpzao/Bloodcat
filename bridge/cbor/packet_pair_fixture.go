// SPDX-License-Identifier: BSD-3-Clause
// In-memory datagram pair used only for synthetic boundary-size tests.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"math"
	"net"
	"sync"
	"time"
	"unsafe"
)

type memPacketPipe struct {
	done chan struct{}
	once sync.Once
}
type memPacketConn struct {
	pipe   *memPacketPipe
	rx, tx chan []byte
}
type memPacketAddr struct{}

func (memPacketAddr) Network() string { return "memory-packet" }
func (memPacketAddr) String() string  { return "memory-packet" }
func (c *memPacketConn) Read(b []byte) (int, error) {
	select {
	case p := <-c.rx:
		return copy(b, p), nil
	case <-c.pipe.done:
		return 0, net.ErrClosed
	}
}
func (c *memPacketConn) Write(b []byte) (int, error) {
	p := append([]byte{}, b...)
	select {
	case c.tx <- p:
		return len(b), nil
	case <-c.pipe.done:
		return 0, net.ErrClosed
	}
}
func (c *memPacketConn) Close() error                   { c.pipe.once.Do(func() { close(c.pipe.done) }); return nil }
func (*memPacketConn) LocalAddr() net.Addr              { return memPacketAddr{} }
func (*memPacketConn) RemoteAddr() net.Addr             { return memPacketAddr{} }
func (*memPacketConn) SetDeadline(time.Time) error      { return nil }
func (*memPacketConn) SetReadDeadline(time.Time) error  { return nil }
func (*memPacketConn) SetWriteDeadline(time.Time) error { return nil }

//export bc_packet_pair_fixture
func bc_packet_pair_fixture(out *C.uint64_t, n C.uint64_t) C.int32_t {
	if out == nil || n != 2 {
		return -1
	}
	p := &memPacketPipe{done: make(chan struct{})}
	a, b := make(chan []byte, 4), make(chan []byte, 4)
	x, y := &memPacketConn{pipe: p, rx: a, tx: b}, &memPacketConn{pipe: p, rx: b, tx: a}
	connHandles.Lock()
	defer connHandles.Unlock()
	if connHandles.next >= math.MaxInt64-2 {
		return -1
	}
	connHandles.next++
	id1 := connHandles.next
	connHandles.entries[id1] = x
	connHandles.next++
	id2 := connHandles.next
	connHandles.entries[id2] = y
	ids := unsafe.Slice(out, 2)
	ids[0] = C.uint64_t(id1)
	ids[1] = C.uint64_t(id2)
	return 0
}
