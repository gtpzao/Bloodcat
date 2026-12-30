// SPDX-License-Identifier: BSD-3-Clause
// Generic presentation and codec error adapter. No files or network.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"unsafe"
)

//export bc_codec_display
func bc_codec_display(op C.int32_t, in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || n == 0 || n > 1048576 || out == nil || cap > 4194304 {
		return -1
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n))
	var result []byte
	switch op {
	case 0:
		var b bytes.Buffer
		if e := json.Indent(&b, raw, "", "    "); e != nil {
			return -1
		}
		result = b.Bytes()
	case 1:
		_, e := base64.RawURLEncoding.DecodeString(string(raw))
		if e != nil {
			result = []byte(e.Error())
		}
	case 2:
		_, e := decodeTyped(raw)
		if e != nil {
			result = []byte(e.Error())
		}
	default:
		return -1
	}
	if uint64(len(result)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(result)), result)
	return C.int64_t(len(result))
}
