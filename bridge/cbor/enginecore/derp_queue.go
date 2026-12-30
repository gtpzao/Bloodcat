// Generic synchronous DERP callback queue. Copies borrowed packet bytes,
// bounds queued work, and releases blocked callbacks on shutdown.
package enginecore

import (
	"bytes"
	"sync"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"time"
)

type DERPEvent struct {
	ID     uint64
	Region tailcfg.DERPRegionID
	Source key.NodePublic
	Packet []byte
	reply  chan bool
}
type DERPQueue struct {
	mu      sync.Mutex
	next    uint64
	pending map[uint64]*DERPEvent
	work    chan *DERPEvent
	done    chan struct{}
	closed  bool
	prefix  []byte
}

func NewDERPQueue(prefix []byte) *DERPQueue {
	return &DERPQueue{prefix: append([]byte(nil), prefix...), pending: map[uint64]*DERPEvent{}, work: make(chan *DERPEvent, 64), done: make(chan struct{})}
}
func (q *DERPQueue) Dispatch(region tailcfg.DERPRegionID, src key.NodePublic, pkt []byte) bool {
	if len(pkt) > 65536 || !bytes.HasPrefix(pkt, q.prefix) {
		return false
	}
	q.mu.Lock()
	if q.closed || len(q.pending) >= 64 || q.next == ^uint64(0) {
		q.mu.Unlock()
		return false
	}
	q.next++
	ev := &DERPEvent{ID: q.next, Region: region, Source: src, Packet: append([]byte(nil), pkt...), reply: make(chan bool, 1)}
	q.pending[ev.ID] = ev
	q.mu.Unlock()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	defer func() { q.mu.Lock(); delete(q.pending, ev.ID); q.mu.Unlock() }()
	select {
	case q.work <- ev:
	case <-q.done:
		return false
	case <-timer.C:
		return false
	}
	select {
	case v := <-ev.reply:
		return v
	case <-q.done:
		return false
	case <-timer.C:
		return false
	}
}
func (q *DERPQueue) Next(timeout time.Duration) (*DERPEvent, bool) {
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case <-q.done:
			return nil, false
		case <-t.C:
			return nil, false
		case ev := <-q.work:
			q.mu.Lock()
			valid := !q.closed && q.pending[ev.ID] != nil
			q.mu.Unlock()
			if valid {
				return ev, true
			}
		}
	}
}
func (q *DERPQueue) Respond(id uint64, handled bool) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	ev := q.pending[id]
	if q.closed || ev == nil {
		return false
	}
	delete(q.pending, id)
	ev.reply <- handled
	return true
}
func (q *DERPQueue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.closed = true
	clear(q.pending)
	close(q.done)
}
