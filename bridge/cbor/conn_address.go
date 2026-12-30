// Generic existing connection endpoint inspection; no socket creation.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"net"
	"unsafe"
)

//export bc_conn_address
func bc_conn_address(id C.uint64_t, remote C.int32_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	c := connLookup(uint64(id))
	if c == nil || out == nil || cap < 512 || cap > 4096 || remote < 0 || remote > 1 {
		return -1
	}
	a := c.LocalAddr()
	if remote == 1 {
		a = c.RemoteAddr()
	}
	if a == nil {
		return 0
	}
	kind := "other"
	switch a.(type) {
	case *net.TCPAddr:
		kind = "tcp"
	case *net.UDPAddr:
		kind = "udp"
	}
	raw, e := json.Marshal(map[string]string{"kind": kind, "network": a.Network(), "address": a.String()})
	if e != nil || uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}
