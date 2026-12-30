// SPDX-License-Identifier: BSD-3-Clause
// Generic bounded TXT resolution, used only within the isolated test network.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"os"
	"time"
	"unsafe"
)

//export bc_cli_lookup_txt
func bc_cli_lookup_txt(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || out == nil || n == 0 || n > 254 || cap < 512 || cap > maxInput {
		return -1
	}
	name := string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var r net.Resolver
	if fixture := os.Getenv("BLOODCAT_TEST_DNS_ADDR"); fixture != "" {
		a, e := netip.ParseAddrPort(fixture)
		if e != nil || !a.Addr().IsLoopback() || a.Port() == 0 {
			return -1
		}
		r.PreferGo = true
		r.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			if network != "udp" && network != "tcp" {
				return nil, fmt.Errorf("invalid DNS fixture protocol")
			}
			var d net.Dialer
			return d.DialContext(ctx, network, a.String())
		}
	}
	rows, e := r.LookupTXT(ctx, name)
	errstr := ""
	if e != nil {
		errstr = e.Error()
	}
	b, e := json.Marshal(map[string]any{"records": rows, "error": errstr})
	if e != nil || uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}
