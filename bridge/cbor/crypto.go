// Generic cryptographic primitives, delegated to Go's original crypto packages.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"crypto/rand"
	"crypto/subtle"
	"unsafe"
)

//export bc_random
func bc_random(out *C.uint8_t, n C.uint64_t) C.int32_t {
	if out == nil || n > maxInput {
		return -1
	}
	_, e := rand.Read(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(n)))
	if e != nil {
		return -1
	}
	return 0
}

//export bc_ct_equal
func bc_ct_equal(a, b *C.uint8_t, n C.uint64_t) C.int32_t {
	if a == nil || b == nil || n > maxInput {
		return -1
	}
	return C.int32_t(subtle.ConstantTimeCompare(unsafe.Slice((*byte)(unsafe.Pointer(a)), int(n)), unsafe.Slice((*byte)(unsafe.Pointer(b)), int(n))))
}
