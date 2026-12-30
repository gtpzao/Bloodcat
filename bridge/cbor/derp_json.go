// JSON adapter for the pinned tailcfg.DERPMap dependency; no network, cache
// or Tailcat policy. The caller supplies the raw JSON bytes.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"tailscale.com/tailcfg"
	"unsafe"
)

//export bc_derp_decode_json
func bc_derp_decode_json(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || n == 0 || uint64(n) > uint64(^uint(0)>>1) {
		return -1
	}
	var dm tailcfg.DERPMap
	if err := json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &dm); err != nil {
		return -1
	}
	raw, err := json.Marshal(&dm)
	if err != nil {
		return -1
	}
	// Size query and retry use the same deterministic marshal operation.
	if cap == 0 {
		return C.int64_t(len(raw))
	}
	if out == nil || uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}

//export bc_derp_region_json
func bc_derp_region_json(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || n == 0 || uint64(n) > uint64(^uint(0)>>1) {
		return -1
	}
	var reg tailcfg.DERPRegion
	if err := json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &reg); err != nil {
		return -1
	}
	raw, e := json.Marshal(&reg)
	if e != nil {
		return -1
	}
	if cap == 0 {
		return C.int64_t(len(raw))
	}
	if out == nil || uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}
