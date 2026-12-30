//go:build js && wasm

package main

import (
	"bloodcat.local/cborbridge/codec"
	"encoding/hex"
	"fmt"
	"syscall/js"
)

func registerBrowserCBOR(obj js.Value) {
	register(obj, "cborEncode", 1, func(a []js.Value) (string, error) {
		if a[0].Type() != js.TypeString {
			return "", fmt.Errorf("descriptor")
		}
		v, e := codec.Encode([]byte(a[0].String()))
		return hex.EncodeToString(v), e
	})
	register(obj, "cborDecodeTyped", 1, func(a []js.Value) (string, error) {
		if a[0].Type() != js.TypeString {
			return "", fmt.Errorf("schema")
		}
		v, e := codec.DecodeTyped([]byte(a[0].String()))
		return string(v), e
	})
}
