// Generic non-cryptographic random selection for DERP ordering.
package main

/*
#include <stdint.h>
*/
import "C"
import "math/rand"

//export bc_rand_intn
func bc_rand_intn(n C.uint64_t) C.uint64_t {
	if n == 0 || uint64(n) > uint64(^uint(0)>>1) {
		return 0
	}
	return C.uint64_t(rand.Intn(int(n)))
}
