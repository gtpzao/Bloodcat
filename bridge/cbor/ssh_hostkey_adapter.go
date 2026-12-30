// SPDX-License-Identifier: BSD-3-Clause
// Generic Ed25519 and PKCS#8 dependencies. No key paths, storage or policy here.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	gossh "golang.org/x/crypto/ssh"
	"unsafe"
)

//export bc_ssh_hostkey_generate
func bc_ssh_hostkey_generate(out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if out == nil || cap < 512 || cap > 65536 {
		return -1
	}
	_, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		return -1
	}
	raw, e := x509.MarshalPKCS8PrivateKey(priv)
	if e != nil {
		return -1
	}
	p := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})
	if uint64(len(p)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(p)), p)
	return C.int64_t(len(p))
}

//export bc_ssh_hostkey_validate
func bc_ssh_hostkey_validate(in *C.uint8_t, n C.uint64_t) C.int32_t {
	if in == nil || n == 0 || n > 65536 {
		return -1
	}
	signer, e := gossh.ParsePrivateKey(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if e != nil || signer.PublicKey().Type() != gossh.KeyAlgoED25519 {
		return -1
	}
	return 0
}
