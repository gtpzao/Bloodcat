// SPDX-License-Identifier: BSD-3-Clause
package enginecore

import (
	"net"
	"testing"
	"time"
)

func TestFlowQueueHeldDeliveryLifetime(t *testing.T) {
	q := NewFlowQueueWithTimeout(0)
	defer q.Close()
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	done := make(chan struct{})
	go func() { q.deliverHeld(7, a, false, true); close(done) }()
	_, d, ok := q.NextKind(2, time.Second)
	if !ok || d == nil || d.Token != 7 || d.Release == nil {
		t.Fatal("held delivery missing")
	}
	select {
	case <-done:
		t.Fatal("handler returned before Blood released conn")
	case <-time.After(30 * time.Millisecond):
	}
	d.Release()
	d.Release()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("held handler did not return after release")
	}
}
func TestFlowQueueHeldShutdownUnblocks(t *testing.T) {
	q := NewFlowQueueWithTimeout(0)
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	done := make(chan struct{})
	go func() { q.deliverHeld(8, a, false, true); close(done) }()
	_, d, ok := q.NextKind(2, time.Second)
	if !ok || d == nil || d.Release == nil {
		t.Fatal("held delivery missing")
	}
	closed := make(chan struct{})
	go func() { q.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("queue close blocked")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("held handler blocked after shutdown")
	}
	d.Release()
}
