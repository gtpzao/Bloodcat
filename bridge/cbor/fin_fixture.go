// SPDX-License-Identifier: BSD-3-Clause
// Synthetic in-memory gVisor FIN retransmission fixture.
// No operating-system sockets, addresses are documentation-only.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"io"
	"math"
	"sync"
	"time"
	"unsafe"
)

type finFixture struct {
	cancel         context.CancelFunc
	client, server *gonet.TCPConn
	cs, ss         *stack.Stack
	cl, sl         *channel.Endpoint
	retransmitted  chan struct{}
	tasks          sync.WaitGroup
}

func newFinStack(addr tcpip.Address) (*stack.Stack, *channel.Endpoint, bool) {
	s := stack.New(stack.Options{NetworkProtocols: []stack.NetworkProtocolFactory{ipv4.NewProtocol}, TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol}})
	ep := channel.New(16, 1500, "")
	if e := s.CreateNIC(1, ep); e != nil {
		ep.Close()
		s.Close()
		s.Wait()
		return nil, nil, false
	}
	if e := s.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: addr.WithPrefix()}, stack.AddressProperties{}); e != nil {
		ep.Close()
		s.Close()
		s.Wait()
		return nil, nil, false
	}
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: 1}})
	return s, ep, true
}
func finFlags(pkt *stack.PacketBuffer) header.TCPFlags {
	v := pkt.ToView()
	defer v.Release()
	ip := header.IPv4(v.AsSlice())
	if ip.TransportProtocol() != tcp.ProtocolNumber {
		return 0
	}
	return header.TCP(ip[ip.HeaderLength():]).Flags()
}
func finRelay(ctx context.Context, src, dst *channel.Endpoint, forward func(*stack.PacketBuffer) bool) {
	for {
		p := src.ReadContext(ctx)
		if p == nil {
			return
		}
		if forward == nil || forward(p) {
			in := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: p.ToBuffer()})
			dst.InjectInbound(p.NetworkProtocolNumber, in)
			in.DecRef()
		}
		p.DecRef()
	}
}
func (f *finFixture) cleanup() {
	f.cancel()
	if f.client != nil {
		f.client.Close()
	}
	if f.server != nil {
		f.server.Close()
	}
	if f.cl != nil {
		f.cl.Close()
	}
	if f.sl != nil {
		f.sl.Close()
	}
	f.tasks.Wait()
	if f.cs != nil {
		f.cs.Close()
		f.cs.Wait()
	}
	if f.ss != nil {
		f.ss.Close()
		f.ss.Wait()
	}
}

var finFixtures = struct {
	sync.Mutex
	entries map[uint64]*finFixture
}{entries: map[uint64]*finFixture{}}

//export bc_fin_fixture_new
func bc_fin_fixture_new(out *C.uint64_t, n C.uint64_t) C.int32_t {
	if out == nil || n != 2 {
		return -1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	f := &finFixture{cancel: cancel, retransmitted: make(chan struct{})}
	ok := false
	defer func() {
		if !ok {
			f.cleanup()
		}
	}()
	ca, sa := tcpip.AddrFrom4([4]byte{192, 0, 2, 1}), tcpip.AddrFrom4([4]byte{192, 0, 2, 2})
	f.cs, f.cl, ok = newFinStack(ca)
	if !ok {
		return -2
	}
	ok = false
	var yes bool
	f.ss, f.sl, yes = newFinStack(sa)
	if !yes {
		return -2
	}
	first := make(chan struct{})
	count := 0
	f.tasks.Add(2)
	go func() { defer f.tasks.Done(); finRelay(ctx, f.cl, f.sl, nil) }()
	go func() {
		defer f.tasks.Done()
		finRelay(ctx, f.sl, f.cl, func(p *stack.PacketBuffer) bool {
			if finFlags(p)&header.TCPFlagFin == 0 {
				return true
			}
			count++
			if count == 1 {
				close(first)
				return false
			}
			if count == 2 {
				close(f.retransmitted)
			}
			return true
		})
	}()
	ln, e := gonet.ListenTCP(f.ss, tcpip.FullAddress{NIC: 1, Addr: sa, Port: 1234}, ipv4.ProtocolNumber)
	if e != nil {
		return -3
	}
	defer ln.Close()
	accepted := make(chan *gonet.TCPConn, 1)
	go func() {
		c, e := ln.Accept()
		if e == nil {
			accepted <- c.(*gonet.TCPConn)
		}
	}()
	client, e := gonet.DialContextTCP(ctx, f.cs, tcpip.FullAddress{NIC: 1, Addr: sa, Port: 1234}, ipv4.ProtocolNumber)
	if e != nil {
		return -4
	}
	f.client = client
	select {
	case f.server = <-accepted:
	case <-ctx.Done():
		return -4
	}
	f.server.SetReadDeadline(time.Now().Add(time.Second))
	if f.client.CloseWrite() != nil {
		return -5
	}
	if _, e = io.Copy(io.Discard, f.server); e != nil {
		return -5
	}
	if f.server.CloseWrite() != nil {
		return -5
	}
	select {
	case <-first:
	case <-ctx.Done():
		return -6
	}
	connHandles.Lock()
	if connHandles.next >= math.MaxInt64 {
		connHandles.Unlock()
		return -7
	}
	connHandles.next++
	id := connHandles.next
	connHandles.entries[id] = f.server
	connHandles.Unlock()
	finFixtures.Lock()
	finFixtures.entries[id] = f
	finFixtures.Unlock()
	ids := unsafe.Slice(out, 2)
	ids[0] = C.uint64_t(id)
	ids[1] = C.uint64_t(id)
	ok = true
	return 0
}

//export bc_fin_fixture_check
func bc_fin_fixture_check(id C.uint64_t) C.int32_t {
	finFixtures.Lock()
	f := finFixtures.entries[uint64(id)]
	delete(finFixtures.entries, uint64(id))
	finFixtures.Unlock()
	if f == nil {
		return -1
	}
	defer f.cleanup()
	if connLookup(uint64(id)) != nil {
		_ = bc_conn_close(id)
		return -2
	}
	select {
	case <-f.retransmitted:
	case <-time.After(2 * time.Second):
		return -3
	}
	f.client.SetReadDeadline(time.Now().Add(time.Second))
	n, e := f.client.Read(make([]byte, 1))
	if n != 0 || e != io.EOF {
		return -4
	}
	return 0
}
