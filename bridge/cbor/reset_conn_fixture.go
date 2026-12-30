// SPDX-License-Identifier: BSD-3-Clause
// Synthetic in-memory reset before handler, using pinned gVisor stacks.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"reflect"
	"time"
	"unsafe"
)

//export bc_reset_conn_fixture
func bc_reset_conn_fixture() C.uint64_t {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	f := &finFixture{cancel: cancel}
	ok := false
	defer func() {
		if !ok {
			f.cleanup()
		}
	}()
	ca, sa := tcpip.AddrFrom4([4]byte{192, 0, 2, 1}), tcpip.AddrFrom4([4]byte{192, 0, 2, 2})
	var yes bool
	f.cs, f.cl, yes = newFinStack(ca)
	if !yes {
		return 0
	}
	f.ss, f.sl, yes = newFinStack(sa)
	if !yes {
		return 0
	}
	f.tasks.Add(2)
	go func() { defer f.tasks.Done(); finRelay(ctx, f.cl, f.sl, nil) }()
	go func() { defer f.tasks.Done(); finRelay(ctx, f.sl, f.cl, nil) }()
	ln, e := gonet.ListenTCP(f.ss, tcpip.FullAddress{NIC: 1, Addr: sa, Port: 1234}, ipv4.ProtocolNumber)
	if e != nil {
		return 0
	}
	defer ln.Close()
	accepted := make(chan *gonet.TCPConn, 1)
	go func() {
		c, e := ln.Accept()
		if e == nil {
			accepted <- c.(*gonet.TCPConn)
		}
	}()
	f.client, e = gonet.DialContextTCP(ctx, f.cs, tcpip.FullAddress{NIC: 1, Addr: sa, Port: 1234}, ipv4.ProtocolNumber)
	if e != nil {
		return 0
	}
	select {
	case f.server = <-accepted:
	case <-ctx.Done():
		return 0
	}
	v := reflect.ValueOf(f.client).Elem().FieldByName("ep")
	if !v.IsValid() || !v.CanAddr() {
		return 0
	}
	ep, yes := reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem().Interface().(tcpip.Endpoint)
	if !yes {
		return 0
	}
	ep.Abort()
	for f.server.RemoteAddr() != nil {
		select {
		case <-ctx.Done():
			return 0
		case <-time.After(10 * time.Millisecond):
		}
	}
	id := registerConn(f.server)
	if id == 0 {
		return 0
	}
	connHandles.Lock()
	connHandles.releases[id] = f.cleanup
	connHandles.Unlock()
	ok = true
	return C.uint64_t(id)
}
