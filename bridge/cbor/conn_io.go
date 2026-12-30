// Generic conn operations. Connection handles can only be created by existing
// in-memory or isolated-engine bridges. No independent listener/dial path.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"time"
	"unsafe"
)

// Return the byte count separately from error status, even on partial I/O.
func connStatus(err error) C.int32_t {
	if err == nil {
		return 0
	}
	if errors.Is(err, io.EOF) {
		return 1
	}
	if errors.Is(err, net.ErrClosed) {
		return 2
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return 3
	}
	return 4
}

func connBytes(p *C.uint8_t, n C.uint64_t) ([]byte, bool) {
	if n > 65536 || (p == nil && n != 0) {
		return nil, false
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(p)), int(n)), true
}

//export bc_conn_io
func bc_conn_io(id C.uint64_t, write C.int32_t, buf *C.uint8_t, n C.uint64_t, status *C.int32_t) C.int64_t {
	if status == nil {
		return -1
	}
	*status = 4
	c := connLookup(uint64(id))
	b, ok := connBytes(buf, n)
	if c == nil || !ok {
		return -1
	}
	var count int
	var e error
	if write == 0 {
		count, e = c.Read(b)
	} else if write == 1 {
		count, e = c.Write(b)
	} else {
		return -1
	}
	*status = connStatus(e)
	return C.int64_t(count)
}

// Relative monotonic duration for test caller; zero clears, negative expires.
//
//export bc_conn_deadline
func bc_conn_deadline(id C.uint64_t, mode C.int32_t, ns C.int64_t) C.int32_t {
	c := connLookup(uint64(id))
	if c == nil {
		return -1
	}
	var deadline time.Time
	if ns != 0 {
		deadline = time.Now().Add(time.Duration(ns))
	}
	var e error
	switch mode {
	case 0:
		e = c.SetDeadline(deadline)
	case 1:
		e = c.SetReadDeadline(deadline)
	case 2:
		e = c.SetWriteDeadline(deadline)
	default:
		return -1
	}
	// For net.Pipe a peer close makes SetReadDeadline fail before Read can return EOF.
	if mode == 1 && errors.Is(e, io.ErrClosedPipe) {
		return 5
	}
	return connStatus(e)
}

//export bc_conn_readfrom
func bc_conn_readfrom(id C.uint64_t, buf *C.uint8_t, n C.uint64_t, status *C.int32_t, addr *C.uint8_t, cap C.uint64_t, addrLen *C.uint64_t) C.int64_t {
	if status == nil || addrLen == nil {
		return -1
	}
	*status = 4
	*addrLen = 0
	c := connLookup(uint64(id))
	b, ok := connBytes(buf, n)
	if c == nil || !ok || addr == nil || cap < 512 || cap > 4096 {
		return -1
	}
	pc, ok := c.(net.PacketConn)
	if !ok {
		return -1
	}
	count, a, e := pc.ReadFrom(b)
	*status = connStatus(e)
	if a != nil {
		raw, err := json.Marshal(map[string]string{"network": a.Network(), "address": a.String()})
		if err != nil || uint64(len(raw)) > uint64(cap) {
			*status = 4
			return C.int64_t(count)
		}
		copy(unsafe.Slice((*byte)(unsafe.Pointer(addr)), len(raw)), raw)
		*addrLen = C.uint64_t(len(raw))
	}
	return C.int64_t(count)
}

// WriteTo proof is restricted to the connected peer of an existing guarded
// isolated-engine handle. No arbitrary destination input or OS network access.
//
//export bc_conn_writeto_peer
func bc_conn_writeto_peer(id C.uint64_t, buf *C.uint8_t, n C.uint64_t, status *C.int32_t, expected *C.uint8_t, m C.uint64_t) C.int64_t {
	if status == nil {
		return -1
	}
	*status = 4
	if !runtimeEngineContext() {
		return -1
	}
	c := connLookup(uint64(id))
	b, ok := connBytes(buf, n)
	a, valid := connBytes(expected, m)
	if c == nil || !ok || !valid || m > 512 || c.RemoteAddr() == nil || string(a) != c.RemoteAddr().String() {
		return -1
	}
	pc, ok := c.(net.PacketConn)
	if !ok {
		return -1
	}
	count, e := pc.WriteTo(b, c.RemoteAddr())
	*status = connStatus(e)
	return C.int64_t(count)
}
