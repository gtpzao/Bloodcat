//go:build bloodcat_core

// SPDX-License-Identifier: BSD-3-Clause
package main
/*
#include <stdint.h>
*/
import "C"
// CLI-only QR dependency is deliberately omitted from the resident library.
//export bc_fixture_qr_stderr
func bc_fixture_qr_stderr(in *C.uint8_t,n C.uint64_t,out *C.uint8_t,cap C.uint64_t) C.int64_t {return -1}
