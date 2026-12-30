// SPDX-License-Identifier: BSD-3-Clause
// Generic process-local byte storage. All handle policy remains in Blood.
package main
/*
#include <stdint.h>
*/
import "C"
import ("sync";"unsafe")
const abiSnapshotCap = 2<<20
var abiSnapshot struct{sync.Mutex;version uint64;data []byte}
//export bc_abi_snapshot
func bc_abi_snapshot(op C.uint32_t, expected C.uint64_t, in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t, version *C.uint64_t) C.int64_t {
 abiSnapshot.Lock();defer abiSnapshot.Unlock()
 if op==0 {if version==nil{return -1};*version=C.uint64_t(abiSnapshot.version);if cap==0{return C.int64_t(len(abiSnapshot.data))};if out==nil||uint64(cap)<uint64(len(abiSnapshot.data)){return -2};copy(unsafe.Slice((*byte)(unsafe.Pointer(out)),len(abiSnapshot.data)),abiSnapshot.data);return C.int64_t(len(abiSnapshot.data))}
 if op!=1||n>abiSnapshotCap||(n!=0&&in==nil){return -1}
 if uint64(expected)!=abiSnapshot.version{return 1}
 if abiSnapshot.version==^uint64(0){return -1}
 if n==0{abiSnapshot.data=nil}else{abiSnapshot.data=append([]byte(nil),unsafe.Slice((*byte)(unsafe.Pointer(in)),int(n))...)};abiSnapshot.version++;return 0
}