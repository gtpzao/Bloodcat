//go:build js && wasm

// SPDX-License-Identifier: BSD-3-Clause
// Generic JS host adapter exposing pinned primitives, not Tailcat protocol policy.
package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"go4.org/mem"
	"syscall/js"
	"tailscale.com/types/key"
)

var keep []js.Func

func hexBytes(v js.Value, max int) ([]byte, error) {
	if v.Type() != js.TypeString {
		return nil, errors.New("expected hex")
	}
	s := v.String()
	if len(s) > max*2 {
		return nil, errors.New("input too long")
	}
	return hex.DecodeString(s)
}
func register(obj js.Value, name string, arity int, fn func([]js.Value) (string, error)) {
	f := js.FuncOf(func(_ js.Value, args []js.Value) (answer any) {
		defer func() {
			if recover() != nil {
				answer = map[string]any{"error": "primitive failed"}
			}
		}()
		if len(args) != arity {
			return map[string]any{"error": "invalid arguments"}
		}
		out, e := fn(args)
		if e != nil {
			return map[string]any{"error": e.Error()}
		}
		return map[string]any{"value": out}
	})
	keep = append(keep, f)
	obj.Set(name, f)
}
func exact32(v js.Value) ([]byte, error) {
	b, e := hexBytes(v, 32)
	if e != nil || len(b) != 32 {
		return nil, errors.New("expected 32 bytes")
	}
	return b, nil
}
func main() {
	obj := js.Global().Get("Object").New()
	register(obj, "nodeNew", 0, func(_ []js.Value) (string, error) { k := key.NewNode().Raw32(); return hex.EncodeToString(k[:]), nil })
	register(obj, "nodePublic", 1, func(a []js.Value) (string, error) {
		b, e := exact32(a[0])
		if e != nil {
			return "", e
		}
		return hex.EncodeToString(key.NodePrivateFromRaw32(mem.B(b)).Public().AppendTo(nil)), nil
	})
	register(obj, "discoPublic", 1, func(a []js.Value) (string, error) {
		b, e := exact32(a[0])
		if e != nil {
			return "", e
		}
		return hex.EncodeToString(key.DiscoPrivateFromRaw32(mem.B(b)).Public().AppendTo(nil)), nil
	})
	register(obj, "hmacSHA256", 2, func(a []js.Value) (string, error) {
		k, e := hexBytes(a[0], 1<<20)
		if e != nil {
			return "", e
		}
		b, e := hexBytes(a[1], 1<<20)
		if e != nil {
			return "", e
		}
		h := hmac.New(sha256.New, k)
		_, _ = h.Write(b)
		return hex.EncodeToString(h.Sum(nil)), nil
	})
	register(obj, "random32", 0, func(_ []js.Value) (string, error) {
		b := make([]byte, 32)
		_, e := rand.Read(b)
		return hex.EncodeToString(b), e
	})
	register(obj, "ctEqual", 2, func(a []js.Value) (string, error) {
		x, e := hexBytes(a[0], 1<<20)
		if e != nil {
			return "", e
		}
		y, e := hexBytes(a[1], 1<<20)
		if e != nil {
			return "", e
		}
		if subtle.ConstantTimeCompare(x, y) == 1 {
			return "1", nil
		}
		return "0", nil
	})
	registerBrowserSystems(obj)
	registerBrowserLive(obj)
	registerBrowserCBOR(obj)
	js.Global().Set("bloodcatPrimitiveHost", obj)
	select {}
}
