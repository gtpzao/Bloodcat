// Generic stdio stream-close primitive. No network operations.
package main

/*
#include <stdint.h>
*/
import "C"
import "os"

//export bc_stdout_close
func bc_stdout_close() C.int32_t {
	if os.Stdout.Close() != nil {
		return -1
	}
	return 0
}
