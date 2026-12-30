// Generic netstack flow callback rendezvous; no policy in this package.
// Route requests get an explicit handler token or zero (drop/RST).
package enginecore

import (
	"math"
	"net"
	"net/netip"
	"sync"
	"tailscale.com/net/tsaddr"
	"tailscale.com/types/nettype"
	"tailscale.com/wgengine/netstack"
	"time"
)

type FlowEvent struct {
	ID       uint64
	UDP      bool
	Src, Dst netip.AddrPort
	reply    chan uint64
}
type FlowDelivery struct {
	Token   uint64
	Conn    net.Conn
	UDP     bool
	Release func()
}
type FlowQueue struct {
	mu           sync.Mutex
	next         uint64
	pending      map[uint64]*FlowEvent
	requests     chan *FlowEvent
	deliveries   chan FlowDelivery
	done         chan struct{}
	closed       bool
	routeTimeout time.Duration
	senders      sync.WaitGroup
	drained      chan struct{}
}

func NewFlowQueue() *FlowQueue {
	return NewFlowQueueWithTimeout(time.Second)
}

// Zero timeout preserves original handler rendezvous until server close.
func NewFlowQueueWithTimeout(timeout time.Duration) *FlowQueue {
	return &FlowQueue{pending: map[uint64]*FlowEvent{}, requests: make(chan *FlowEvent, 64), deliveries: make(chan FlowDelivery, 64), done: make(chan struct{}), drained: make(chan struct{}), routeTimeout: timeout}
}
func (q *FlowQueue) Select(udp bool, src, dst netip.AddrPort) uint64 {
	q.mu.Lock()
	if q.closed || q.next == math.MaxInt64 {
		q.mu.Unlock()
		return 0
	}
	q.next++
	ev := &FlowEvent{ID: q.next, UDP: udp, Src: src, Dst: dst, reply: make(chan uint64, 1)}
	q.pending[ev.ID] = ev
	q.mu.Unlock()
	var timeout <-chan time.Time
	if q.routeTimeout > 0 {
		t := time.NewTimer(q.routeTimeout)
		defer t.Stop()
		timeout = t.C
	}
	defer func() { q.mu.Lock(); delete(q.pending, ev.ID); q.mu.Unlock() }()
	select {
	case q.requests <- ev:
	case <-q.done:
		return 0
	case <-timeout:
		return 0
	}
	select {
	case token := <-ev.reply:
		return token
	case <-q.done:
		return 0
	case <-timeout:
		return 0
	}
}
func (q *FlowQueue) Respond(id, token uint64) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	ev := q.pending[id]
	if q.closed || ev == nil {
		return false
	}
	delete(q.pending, id)
	ev.reply <- token
	return true
}
func (q *FlowQueue) deliver(token uint64, c net.Conn, udp bool) { q.deliverHeld(token, c, udp, false) }
func (q *FlowQueue) deliverHeld(token uint64, c net.Conn, udp, hold bool) {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		c.Close()
		return
	}
	q.senders.Add(1)
	q.mu.Unlock()
	defer q.senders.Done()
	// Backpressure preserves pending Accept semantics instead of dropping the
	// connection just because the delivery buffer is full.
	var release func()
	var released chan struct{}
	if hold {
		released = make(chan struct{})
		var once sync.Once
		release = func() { once.Do(func() { close(released) }) }
	}
	select {
	case q.deliveries <- FlowDelivery{Token: token, Conn: c, UDP: udp, Release: release}:
		// The pinned netstack removes dynamically installed subnet addresses when
		// its TCP handler returns. Keep it alive until Blood closes its handle.
		if hold {
			select {
			case <-released:
			case <-q.done:
			}
		}
	case <-q.done:
		c.Close()
	}
}
func (q *FlowQueue) Install(ns *netstack.Impl) {
	ns.GetTCPHandlerForFlow = func(src, dst netip.AddrPort) (func(net.Conn), bool) {
		token := q.Select(false, src, dst)
		if token == 0 {
			return nil, true
		}
		return func(c net.Conn) { q.deliverHeld(token, c, false, !tsaddr.IsTailscaleIP(dst.Addr())) }, true
	}
	ns.GetUDPHandlerForFlow = func(src, dst netip.AddrPort) (func(nettype.ConnPacketConn), bool) {
		token := q.Select(true, src, dst)
		if token == 0 {
			return nil, true
		}
		return func(c nettype.ConnPacketConn) { q.deliver(token, c, true) }, true
	}
}
func (q *FlowQueue) Next(timeout time.Duration) (*FlowEvent, *FlowDelivery, bool) {
	return q.NextKind(0, timeout)
}

// kind 1 route only; kind 2 delivery only. Separate consumers prevent
// a blocked accepted connection from starving route decisions.
func (q *FlowQueue) NextKind(kind int, timeout time.Duration) (*FlowEvent, *FlowDelivery, bool) {
	var requests <-chan *FlowEvent
	var deliveries <-chan FlowDelivery
	if kind == 0 || kind == 1 {
		requests = q.requests
	}
	if kind == 0 || kind == 2 {
		deliveries = q.deliveries
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case <-q.done:
			return nil, nil, false
		case <-t.C:
			return nil, nil, false
		case r := <-requests:
			q.mu.Lock()
			valid := !q.closed && q.pending[r.ID] != nil
			q.mu.Unlock()
			if valid {
				return r, nil, true
			}
		case d := <-deliveries:
			q.mu.Lock()
			closed := q.closed
			q.mu.Unlock()
			if closed {
				d.Conn.Close()
				return nil, nil, false
			}
			return nil, &d, true
		}
	}
}
func (q *FlowQueue) Close() {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		<-q.drained
		return
	}
	q.closed = true
	clear(q.pending)
	close(q.done)
	q.mu.Unlock()
	q.senders.Wait()
	defer close(q.drained)
	for {
		select {
		case d := <-q.deliveries:
			d.Conn.Close()
		default:
			return
		}
	}
}
