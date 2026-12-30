// Generic context cancellation/status; no network action.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"errors"
)

//export bc_io_context_status
func bc_io_context_status(h C.uint64_t) C.int32_t {
	ctx, ok := ioContext(uint64(h))
	if !ok {
		return -1
	}
	err := ctx.Err()
	if err == nil {
		return 0
	}
	if errors.Is(err, context.Canceled) {
		return 1
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return 2
	}
	return -1
}
