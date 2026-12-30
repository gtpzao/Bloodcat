// Generic wrappers of original Tailscale key and Go HMAC primitives.
// Secret bytes are caller-owned and are never logged.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"crypto/hmac"
	"crypto/sha256"
	"go4.org/mem"
	"tailscale.com/types/key"
	"unsafe"
)

func out32(p *C.uint8_t) []byte { return unsafe.Slice((*byte)(unsafe.Pointer(p)), 32) }

//export bc_node_new
func bc_node_new(out *C.uint8_t) (ret C.int32_t) {
	defer func() {
		if recover() != nil {
			ret = -1
		}
	}()
	if out == nil {
		return -1
	}
	k := key.NewNode().Raw32()
	copy(out32(out), k[:])
	return 0
}

//export bc_node_public
func bc_node_public(in, out *C.uint8_t) (ret C.int32_t) {
	defer func() {
		if recover() != nil {
			ret = -1
		}
	}()
	if in == nil || out == nil {
		return -1
	}
	k := key.NodePrivateFromRaw32(mem.B(out32(in))).Public()
	copy(out32(out), k.AppendTo(nil))
	return 0
}

//export bc_disco_public
func bc_disco_public(in, out *C.uint8_t) (ret C.int32_t) {
	defer func() {
		if recover() != nil {
			ret = -1
		}
	}()
	if in == nil || out == nil {
		return -1
	}
	k := key.DiscoPrivateFromRaw32(mem.B(out32(in))).Public()
	copy(out32(out), k.AppendTo(nil))
	return 0
}

//export bc_hmac_sha256
func bc_hmac_sha256(secret *C.uint8_t, n C.uint64_t, msg *C.uint8_t, m C.uint64_t, out *C.uint8_t) C.int32_t {
	if secret == nil || msg == nil || out == nil || n > maxInput || m > maxInput {
		return -1
	}
	h := hmac.New(sha256.New, unsafe.Slice((*byte)(unsafe.Pointer(secret)), int(n)))
	h.Write(unsafe.Slice((*byte)(unsafe.Pointer(msg)), int(m)))
	copy(out32(out), h.Sum(nil))
	return 0
}
