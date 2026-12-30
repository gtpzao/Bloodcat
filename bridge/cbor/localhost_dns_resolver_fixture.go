// SPDX-License-Identifier: BSD-3-Clause
// Fixture only: Go's standard Resolver and loopback listener dependency; Blood serves each pipe.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type dnsResolverFixture struct {
	pending chan uint64
	done    chan struct{}
	cancel  context.CancelFunc
	result  []byte
}

var dnsFixtures = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*dnsResolverFixture
}{entries: map[uint64]*dnsResolverFixture{}}

func dnsResolverFixtureGet(id uint64) *dnsResolverFixture {
	dnsFixtures.Lock()
	defer dnsFixtures.Unlock()
	return dnsFixtures.entries[id]
}
func localResolverResult(ctx context.Context, r *net.Resolver) map[string]any {
	out := map[string]any{}
	names := []string{"sub.localhost", "SUB.LOCALHOST", "deep.sub.localhost"}
	lookups := 0
	for _, name := range names {
		a, e := r.LookupIPAddr(ctx, name)
		if e != nil {
			return map[string]any{"error": fmt.Sprint(e)}
		}
		var v4, v6 bool
		for _, x := range a {
			if !x.IP.IsLoopback() {
				return map[string]any{"error": "non-loopback address"}
			}
			if x.IP.Equal(net.IPv4(127, 0, 0, 1)) {
				v4 = true
			}
			if x.IP.Equal(net.IPv6loopback) {
				v6 = true
			}
		}
		if !v4 || !v6 {
			return map[string]any{"error": "missing family"}
		}
		lookups++
	}
	_, e := r.LookupIPAddr(ctx, "tailcat-test.invalid")
	var de *net.DNSError
	if e == nil || !errors.As(e, &de) || !de.IsNotFound {
		return map[string]any{"error": "NXDOMAIN not preserved"}
	}
	fallback := 0
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
		ln, e := net.Listen("tcp", addr)
		if e != nil {
			continue
		}
		go func(l net.Listener) {
			c, e := l.Accept()
			if e == nil {
				defer c.Close()
				c.Write([]byte("hi"))
			}
		}(ln)
		port := ln.Addr().(*net.TCPAddr).Port
		d := &net.Dialer{Resolver: r, Timeout: 5 * time.Second, Control: func(network, address string, _ syscall.RawConn) error {
			a, e := netip.ParseAddrPort(address)
			if e != nil || !a.Addr().IsLoopback() {
				return errors.New("non-loopback dial forbidden")
			}
			return nil
		}}
		c, e := d.DialContext(ctx, "tcp", net.JoinHostPort("sub.localhost", strconv.Itoa(port)))
		if e != nil {
			ln.Close()
			return map[string]any{"error": e.Error()}
		}
		buf := make([]byte, 2)
		_, e = io.ReadFull(c, buf)
		c.Close()
		ln.Close()
		if e != nil || string(buf) != "hi" {
			return map[string]any{"error": "fallback response mismatch"}
		}
		fallback++
	}
	out["lookups"] = lookups
	out["nxdomain"] = true
	out["fallback"] = fallback
	out["error"] = ""
	return out
}

//export bc_dns_fixture_start
func bc_dns_fixture_start() C.uint64_t {
	if !isolatedEngineContext() {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	f := &dnsResolverFixture{pending: make(chan uint64, 16), done: make(chan struct{}), cancel: cancel}
	dnsFixtures.Lock()
	dnsFixtures.next++
	id := dnsFixtures.next
	dnsFixtures.entries[id] = f
	dnsFixtures.Unlock()
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		c, s := net.Pipe()
		h := registerConn(s)
		if h == 0 {
			c.Close()
			s.Close()
			return nil, errors.New("pipe registration failed")
		}
		select {
		case f.pending <- h:
			return c, nil
		case <-ctx.Done():
			c.Close()
			bc_conn_close(C.uint64_t(h))
			return nil, ctx.Err()
		}
	}}
	go func() { defer close(f.done); defer cancel(); f.result, _ = json.Marshal(localResolverResult(ctx, r)) }()
	return C.uint64_t(id)
}

//export bc_dns_fixture_pop
func bc_dns_fixture_pop(id C.uint64_t) C.int64_t {
	f := dnsResolverFixtureGet(uint64(id))
	if f == nil {
		return -1
	}
	select {
	case h := <-f.pending:
		return C.int64_t(h)
	case <-f.done:
		return -1
	case <-time.After(200 * time.Millisecond):
		return 0
	}
}

//export bc_dns_fixture_finish
func bc_dns_fixture_finish(id C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	f := dnsResolverFixtureGet(uint64(id))
	if f == nil || out == nil {
		return -1
	}
	select {
	case <-f.done:
	case <-time.After(3 * time.Second):
		f.cancel()
		return -1
	}
	if uint64(cap) < uint64(len(f.result)) {
		return -1
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(f.result)), f.result)
	dnsFixtures.Lock()
	delete(dnsFixtures.entries, uint64(id))
	dnsFixtures.Unlock()
	return C.int64_t(len(f.result))
}
