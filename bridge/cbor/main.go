// Generic dependency boundary; common typed CBOR codec shared with browser WASM.
package main
/*
#include <stdint.h>
*/
import "C"
import ("unsafe";"bloodcat.local/cborbridge/codec")
const maxInput=1<<20
func encode(raw []byte)([]byte,error){return codec.Encode(raw)}
func decode(raw []byte)([]byte,error){return codec.Decode(raw)}
func decodeTyped(raw []byte)([]byte,error){return codec.DecodeTyped(raw)}
func main(){}
//export bc_cbor_encode
func bc_cbor_encode(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) (ret C.int64_t) {
	defer func() {
		if recover() != nil {
			ret = -1
		}
	}()
	if in == nil || out == nil || n > maxInput || cap > maxInput {
		return -1
	}
	raw, err := encode(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if err != nil {
		return -1
	}
	if uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(cap)), raw)
	return C.int64_t(len(raw))
}

//export bc_cbor_decode
func bc_cbor_decode(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) (ret C.int64_t) {
	defer func() {
		if recover() != nil {
			ret = -1
		}
	}()
	if in == nil || out == nil || n > maxInput || cap > maxInput {
		return -1
	}
	raw, err := decode(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if err != nil {
		return -1
	}
	if uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(cap)), raw)
	return C.int64_t(len(raw))
}

//export bc_cbor_decode_typed
func bc_cbor_decode_typed(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) (ret C.int64_t) {
	defer func() {
		if recover() != nil {
			ret = -1
		}
	}()
	if in == nil || out == nil || n > maxInput || cap > maxInput {
		return -1
	}
	raw, err := decodeTyped(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if err != nil {
		return -1
	}
	if uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(cap)), raw)
	return C.int64_t(len(raw))
}
