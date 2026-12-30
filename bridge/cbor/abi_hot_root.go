// SPDX-License-Identifier: BSD-3-Clause
// Generic process-local opaque token slot, no object storage or API policy.
package main

/*
#include <stdint.h>
*/
import "C"
import "sync/atomic"

var abiHotRoot atomic.Uint64

//export bc_abi_hot_root
func bc_abi_hot_root(expected, next C.uint64_t) C.uint64_t {
	if next != 0 {
		abiHotRoot.CompareAndSwap(uint64(expected), uint64(next))
	}
	return C.uint64_t(abiHotRoot.Load())
}
