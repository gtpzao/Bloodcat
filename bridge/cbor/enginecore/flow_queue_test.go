// SPDX-License-Identifier: BSD-3-Clause
package enginecore

import (
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestFlowQueueRouteDelivery(t *testing.T) {
	q := NewFlowQueue()
	defer q.Close()
	src := netip.MustParseAddrPort("[fd7a:115c:a1e0::1]:12345")
	dst := netip.MustParseAddrPort("[fd7a:115c:a1e0::2]:8080")
	for _, udp := range []bool{false, true} {
		selected := make(chan uint64, 1)
		go func() { selected <- q.Select(udp, src, dst) }()
		r, d, ok := q.Next(time.Second)
		if !ok || d != nil || r == nil || r.UDP != udp || r.Src != src || r.Dst != dst {
			t.Fatal("incorrect route event")
		}
		if !q.Respond(r.ID, 12) || q.Respond(r.ID, 22) {
			t.Fatal("response not exactly once")
		}
		if <-selected != 12 {
			t.Fatal("wrong token")
		}
		a, b := net.Pipe()
		q.deliver(12, a, udp)
		r, d, ok = q.Next(time.Second)
		if !ok || r != nil || d == nil || d.Token != 12 || d.Conn != a || d.UDP != udp {
			t.Fatal("incorrect delivery")
		}
		d.Conn.Close()
		b.Close()
	}
}

func TestFlowQueueCloseAndDrop(t *testing.T) {
	q := NewFlowQueue()
	src := netip.MustParseAddrPort("[fd7a:115c:a1e0::1]:12345")
	dst := netip.MustParseAddrPort("[fd7a:115c:a1e0::2]:8080")
	done := make(chan uint64, 1)
	go func() { done <- q.Select(false, src, dst) }()
	r, _, ok := q.Next(time.Second)
	if !ok || !q.Respond(r.ID, 0) || <-done != 0 {
		t.Fatal("explicit drop")
	}
	go func() { done <- q.Select(true, src, dst) }()
	r, _, ok = q.Next(time.Second)
	if !ok {
		t.Fatal("missing pending route")
	}
	a, b := net.Pipe()
	defer b.Close()
	q.deliver(42, a, true)
	q.Close()
	select {
	case n := <-done:
		if n != 0 {
			t.Fatal("pending accepted after close")
		}
	case <-time.After(time.Second):
		t.Fatal("pending not released")
	}
	if q.Respond(r.ID, 42) || q.Select(false, src, dst) != 0 {
		t.Fatal("closed accepted route")
	}
	b.SetReadDeadline(time.Now().Add(time.Second))
	if _, e := b.Read(make([]byte, 1)); e == nil {
		t.Fatal("queued conn not closed")
	}
	a2, b2 := net.Pipe()
	q.deliver(42, a2, false)
	b2.SetReadDeadline(time.Now().Add(time.Second))
	if _, e := b2.Read(make([]byte, 1)); e == nil {
		t.Fatal("late conn not closed")
	}
	b2.Close()
	q.Close()
}
func TestFlowQueueTimeout(t *testing.T) {
	q := NewFlowQueue()
	defer q.Close()
	src := netip.MustParseAddrPort("[fd7a:115c:a1e0::1]:12345")
	dst := netip.MustParseAddrPort("[fd7a:115c:a1e0::2]:8080")
	done := make(chan uint64, 1)
	go func() { done <- q.Select(false, src, dst) }()
	r, _, ok := q.Next(time.Second)
	if !ok {
		t.Fatal("missing route")
	}
	select {
	case n := <-done:
		if n != 0 {
			t.Fatal("timeout accepted")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout not released")
	}
	if q.Respond(r.ID, 12) {
		t.Fatal("expired route accepted")
	}
}
func TestFlowQueueBackpressureClose(t *testing.T) {
	q := NewFlowQueueWithTimeout(0)
	peers := make([]net.Conn, 0, 65)
	for i := 0; i < 64; i++ {
		a, b := net.Pipe()
		peers = append(peers, b)
		q.deliver(1, a, false)
	}
	a, b := net.Pipe()
	peers = append(peers, b)
	done := make(chan struct{})
	go func() { q.deliver(1, a, false); close(done) }()
	select {
	case <-done:
		t.Fatal("full delivery queue dropped connection")
	case <-time.After(20 * time.Millisecond):
	}
	q.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("pending delivery not released")
	}
	for _, p := range peers {
		p.SetReadDeadline(time.Now().Add(time.Second))
		if _, e := p.Read(make([]byte, 1)); e == nil {
			t.Fatal("connection leaked")
		}
		p.Close()
	}
}
func TestFlowQueueIndependentRouteConsumer(t *testing.T) {
	q := NewFlowQueueWithTimeout(0)
	defer q.Close()
	a, b := net.Pipe()
	defer b.Close()
	q.deliver(1, a, false)
	src := netip.MustParseAddrPort("[fd7a:115c:a1e0::1]:12345")
	dst := netip.MustParseAddrPort("[fd7a:115c:a1e0::2]:8080")
	done := make(chan uint64, 1)
	go func() { done <- q.Select(false, src, dst) }()
	r, d, ok := q.NextKind(1, time.Second)
	if !ok || r == nil || d != nil {
		t.Fatal("route consumer received delivery")
	}
	if !q.Respond(r.ID, 42) || <-done != 42 {
		t.Fatal("route decision failed")
	}
	r, d, ok = q.NextKind(2, time.Second)
	if !ok || r != nil || d == nil || d.Conn != a {
		t.Fatal("delivery missing")
	}
	d.Conn.Close()
}
func TestFlowQueueNativeWaitsForDecision(t *testing.T) {
	q := NewFlowQueueWithTimeout(0)
	defer q.Close()
	src := netip.MustParseAddrPort("[fd7a:115c:a1e0::1]:12345")
	dst := netip.MustParseAddrPort("[fd7a:115c:a1e0::2]:8080")
	done := make(chan uint64, 1)
	go func() { done <- q.Select(false, src, dst) }()
	r, _, ok := q.NextKind(1, time.Second)
	if !ok {
		t.Fatal("missing route")
	}
	select {
	case <-done:
		t.Fatal("native route timed out")
	case <-time.After(1100 * time.Millisecond):
	}
	if !q.Respond(r.ID, 42) || <-done != 42 {
		t.Fatal("late decision discarded")
	}
}
